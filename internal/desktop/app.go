package desktop

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/itzsepanta/OpenCodeBypass/internal/config"
	"github.com/itzsepanta/OpenCodeBypass/internal/keys"
	"github.com/itzsepanta/OpenCodeBypass/internal/metrics"
	"github.com/itzsepanta/OpenCodeBypass/internal/proxy"
)

const (
	SnapshotEvent    = "gateway:snapshot"
	RequestBodyLimit = 8 << 20
)

type Settings struct {
	UpstreamBaseURL      string `json:"upstreamBaseURL"`
	ListenAddr           string `json:"listenAddr"`
	LogLevel             string `json:"logLevel"`
	NetworkRetryAttempts int    `json:"networkRetryAttempts"`
}

type GatewayState struct {
	Running bool   `json:"running"`
	Address string `json:"address"`
	Error   string `json:"error,omitempty"`
}

type HealthState struct {
	Reachable bool      `json:"reachable"`
	LatencyMS int64     `json:"latencyMs"`
	CheckedAt time.Time `json:"checkedAt,omitempty"`
	Message   string    `json:"message,omitempty"`
}

type LogEntry struct {
	ID            string    `json:"id"`
	At            time.Time `json:"at"`
	Level         string    `json:"level"`
	Message       string    `json:"message"`
	RequestID     string    `json:"requestId,omitempty"`
	Method        string    `json:"method,omitempty"`
	Path          string    `json:"path,omitempty"`
	KeyID         string    `json:"keyId,omitempty"`
	Status        int       `json:"status,omitempty"`
	DurationMS    int64     `json:"durationMs,omitempty"`
	RetryAttempts int       `json:"retryAttempts,omitempty"`
}

type Snapshot struct {
	Settings Settings         `json:"settings"`
	Gateway  GatewayState     `json:"gateway"`
	Health   HealthState      `json:"health"`
	Keys     []keys.KeyInfo   `json:"keys"`
	Metrics  metrics.Snapshot `json:"metrics"`
	Logs     []LogEntry       `json:"logs"`
}

type App struct {
	mu          sync.RWMutex
	lifecycleMu sync.Mutex
	settings    Settings
	state       GatewayState
	health      HealthState
	manager     *keys.MemoryManager
	recorder    *metrics.Recorder
	logs        *logStore
	server      *http.Server
	listener    net.Listener
	handler     atomic.Pointer[handlerBox]
	ctx         context.Context
	cancel      context.CancelFunc
	emitter     func(Snapshot)
}

type handlerBox struct{ handler http.Handler }

func NewApp() *App {
	return NewAppWithSnapshotEmitter(nil)
}

// NewAppWithSnapshotEmitter connects live snapshots to a desktop runtime.
// The callback receives only the same sanitized data exposed by GetSnapshot.
func NewAppWithSnapshotEmitter(emitter func(Snapshot)) *App {
	return &App{
		settings: Settings{ListenAddr: "127.0.0.1:3000", LogLevel: "info", NetworkRetryAttempts: 2},
		manager:  keys.NewMemoryManager(),
		recorder: metrics.NewRecorder(500),
		logs:     newLogStore(500),
		emitter:  emitter,
	}
}

func (a *App) Startup(ctx context.Context) {
	a.mu.Lock()
	a.ctx, a.cancel = context.WithCancel(ctx)
	a.mu.Unlock()
	go a.monitor(a.ctx)
	a.emitSnapshot()
}

func (a *App) Shutdown(context.Context) {
	a.mu.Lock()
	cancel := a.cancel
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	_ = a.StopGateway()
}

func (a *App) GetSnapshot() Snapshot {
	a.mu.RLock()
	settings, state, health := a.settings, a.state, a.health
	a.mu.RUnlock()
	return Snapshot{
		Settings: settings,
		Gateway:  state,
		Health:   health,
		Keys:     a.manager.Snapshot(),
		Metrics:  a.recorder.Snapshot(),
		Logs:     a.logs.Snapshot(),
	}
}

func (a *App) AddKey(secret string) (keys.KeyInfo, error) {
	info, err := a.manager.Add(secret)
	if err != nil {
		return keys.KeyInfo{}, err
	}
	a.emitSnapshot()
	return info, nil
}

func (a *App) RemoveKey(id string) error {
	if err := a.manager.Remove(id); err != nil {
		return err
	}
	a.emitSnapshot()
	return nil
}

func (a *App) ReportError(message string) {
	a.logs.Add(LogEntry{At: time.Now(), Level: "error", Message: message})
	a.emitSnapshot()
}

func (a *App) UpdateSettings(settings Settings) error {
	cfg, err := settings.toConfig()
	if err != nil {
		return err
	}
	if err := config.ValidateRuntime(cfg); err != nil {
		return err
	}

	a.lifecycleMu.Lock()
	defer a.lifecycleMu.Unlock()
	a.mu.RLock()
	running := a.state.Running
	oldServer := a.server
	oldListenAddr := a.settings.ListenAddr
	a.mu.RUnlock()

	var newServer *http.Server
	var newListener net.Listener
	newHandler, err := a.createHandler(cfg)
	if err != nil {
		return err
	}
	if running && settings.ListenAddr != oldListenAddr {
		newServer, newListener, err = a.createServer(cfg)
		if err != nil {
			return err
		}
	}

	a.mu.Lock()
	a.settings = settings
	a.handler.Store(&handlerBox{handler: newHandler})
	if running && newServer != nil {
		a.server, a.listener = newServer, newListener
		a.state = GatewayState{Running: true, Address: newListener.Addr().String()}
	}
	a.mu.Unlock()
	if running && newServer != nil {
		a.serve(newServer, newListener)
		shutdownServer(oldServer)
	}
	a.emitSnapshot()
	return nil
}

func (a *App) StartGateway() error {
	a.lifecycleMu.Lock()
	defer a.lifecycleMu.Unlock()
	a.mu.RLock()
	if a.state.Running {
		a.mu.RUnlock()
		return nil
	}
	settings := a.settings
	a.mu.RUnlock()
	if !hasActiveKey(a.manager.Snapshot()) {
		return errors.New("add at least one active API key before starting the gateway")
	}
	cfg, err := settings.toConfig()
	if err != nil {
		return err
	}
	if err := config.ValidateRuntime(cfg); err != nil {
		return err
	}
	server, listener, err := a.createServer(cfg)
	if err != nil {
		return err
	}
	handler, err := a.createHandler(cfg)
	if err != nil {
		_ = listener.Close()
		return err
	}
	a.mu.Lock()
	a.server, a.listener = server, listener
	a.handler.Store(&handlerBox{handler: handler})
	a.state = GatewayState{Running: true, Address: listener.Addr().String()}
	a.mu.Unlock()
	a.serve(server, listener)
	a.emitSnapshot()
	return nil
}

func (a *App) StopGateway() error {
	a.lifecycleMu.Lock()
	defer a.lifecycleMu.Unlock()
	a.mu.Lock()
	server := a.server
	if server == nil {
		a.state = GatewayState{}
		a.mu.Unlock()
		return nil
	}
	a.server, a.listener = nil, nil
	a.state = GatewayState{}
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		_ = server.Close()
		a.emitSnapshot()
		return fmt.Errorf("stop gateway: %w", err)
	}
	a.emitSnapshot()
	return nil
}

func (a *App) createServer(cfg config.Config) (*http.Server, net.Listener, error) {
	listener, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		return nil, nil, fmt.Errorf("listen on configured loopback address: %w", err)
	}
	server := &http.Server{
		Addr: cfg.ListenAddr, Handler: http.HandlerFunc(a.serveHTTP), ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout: 90 * time.Second, MaxHeaderBytes: 1 << 20,
	}
	return server, listener, nil
}

func (a *App) createHandler(cfg config.Config) (http.Handler, error) {
	target, err := url.Parse(cfg.UpstreamBaseURL)
	if err != nil {
		return nil, errors.New("UPSTREAM_BASE_URL could not be parsed")
	}
	baseTransport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return nil, errors.New("default HTTP transport is not configurable")
	}
	transport := baseTransport.Clone()
	transport.ForceAttemptHTTP2 = true
	logger := slog.New(a.logs.Handler(cfg.LogLevel))
	handler := proxy.NewHandlerWithObserver(target, a.manager,
		proxy.NewRetryingTransport(transport, cfg.NetworkRetryAttempts, RequestBodyLimit, logger), logger, a.recordRequest)
	return handler, nil
}

func (a *App) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if active := a.handler.Load(); active != nil && active.handler != nil {
		active.handler.ServeHTTP(w, r)
		return
	}
	http.Error(w, "gateway is not configured", http.StatusServiceUnavailable)
}

func (a *App) serve(server *http.Server, listener net.Listener) {
	go func() {
		err := server.Serve(listener)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.New(a.logs.Handler(slog.LevelInfo)).Error("gateway server stopped unexpectedly")
		}
		a.mu.Lock()
		if a.server == server {
			a.server, a.listener = nil, nil
			a.state = GatewayState{Error: "gateway server stopped unexpectedly"}
		}
		a.mu.Unlock()
		a.emitSnapshot()
	}()
}

func (a *App) recordRequest(event proxy.RequestEvent) {
	request := metrics.Request{
		ID: event.RequestID, Method: event.Method, Path: event.Path, KeyID: event.KeyID,
		Status: event.Status, DurationMS: event.Duration.Milliseconds(), RetryAttempts: event.RetryAttempts,
	}
	a.recorder.Record(request)
	level := "info"
	if event.Status >= 500 || event.Status == http.StatusUnauthorized {
		level = "error"
	} else if event.Status >= 400 {
		level = "warn"
	}
	a.logs.Add(LogEntry{
		ID: event.RequestID, At: time.Now(), Level: level, Message: "upstream response",
		RequestID: event.RequestID, Method: event.Method, Path: event.Path, KeyID: event.KeyID,
		Status: event.Status, DurationMS: request.DurationMS, RetryAttempts: int(event.RetryAttempts),
	})
	a.emitSnapshot()
}

func (a *App) monitor(ctx context.Context) {
	snapshotTicker := time.NewTicker(time.Second)
	healthTicker := time.NewTicker(5 * time.Second)
	defer snapshotTicker.Stop()
	defer healthTicker.Stop()
	a.checkUpstream()
	for {
		select {
		case <-ctx.Done():
			return
		case <-snapshotTicker.C:
			a.emitSnapshot()
		case <-healthTicker.C:
			a.checkUpstream()
		}
	}
}

func (a *App) checkUpstream() {
	a.mu.RLock()
	rawURL := a.settings.UpstreamBaseURL
	a.mu.RUnlock()
	state := HealthState{CheckedAt: time.Now()}
	u, err := url.Parse(rawURL)
	if err == nil && u.Hostname() != "" && (u.Scheme == "http" || u.Scheme == "https") {
		port := u.Port()
		if port == "" {
			if u.Scheme == "https" {
				port = "443"
			} else {
				port = "80"
			}
		}
		address := net.JoinHostPort(u.Hostname(), port)
		started := time.Now()
		conn, dialErr := net.DialTimeout("tcp", address, 2*time.Second)
		state.LatencyMS = time.Since(started).Milliseconds()
		if dialErr == nil {
			_ = conn.Close()
			state.Reachable = true
		} else {
			state.Message = "upstream is unreachable"
		}
	} else {
		state.Message = "configure a valid upstream URL"
	}
	a.mu.Lock()
	a.health = state
	a.mu.Unlock()
	a.emitSnapshot()
}

func (a *App) emitSnapshot() {
	a.mu.RLock()
	ctx := a.ctx
	a.mu.RUnlock()
	if ctx != nil && ctx.Err() == nil && a.emitter != nil {
		a.emitter(a.GetSnapshot())
	}
}

func (s Settings) toConfig() (config.Config, error) {
	level := slog.LevelInfo
	switch strings.ToLower(s.LogLevel) {
	case "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.Level(1000)
	}
	return config.Config{
		UpstreamBaseURL: s.UpstreamBaseURL, ListenAddr: s.ListenAddr,
		LogLevel: level, NetworkRetryAttempts: s.NetworkRetryAttempts,
	}, nil
}

func hasActiveKey(infos []keys.KeyInfo) bool {
	for _, info := range infos {
		if info.Status == keys.StatusActive {
			return true
		}
	}
	return false
}

func shutdownServer(server *http.Server) {
	if server == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		_ = server.Close()
	}
}

func (s Settings) ListenPort() int {
	_, port, err := net.SplitHostPort(s.ListenAddr)
	if err != nil {
		return 0
	}
	number, _ := strconv.Atoi(port)
	return number
}
