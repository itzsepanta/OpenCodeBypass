package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

const (
	defaultListenAddr = "127.0.0.1:3000"
	defaultLogLevel   = "info"
	defaultAttempts   = 2
	maxAttempts       = 3
)

// Config contains the validated, in-memory runtime configuration.
type Config struct {
	UpstreamBaseURL      string
	ListenAddr           string
	APIKeys              []string
	LogLevel             slog.Level
	NetworkRetryAttempts int
}

// LoadFromEnv reads and validates configuration without including environment
// values in errors, since some settings contain credentials.
func LoadFromEnv(getenv func(string) string) (Config, error) {
	if getenv == nil {
		return Config{}, fmt.Errorf("configuration: environment reader is required")
	}

	upstreamRaw := getenv("UPSTREAM_BASE_URL")
	upstream, err := validateUpstreamURL(upstreamRaw)
	if err != nil {
		return Config{}, err
	}

	keysRaw := getenv("UPSTREAM_API_KEYS_JSON")
	apiKeys, err := parseAPIKeys(keysRaw)
	if err != nil {
		return Config{}, err
	}

	listenAddr := getenv("LISTEN_ADDR")
	if listenAddr == "" {
		listenAddr = defaultListenAddr
	}
	if err := validateListenAddr(listenAddr); err != nil {
		return Config{}, err
	}

	logLevel, err := parseLogLevel(getenv("LOG_LEVEL"))
	if err != nil {
		return Config{}, err
	}

	attempts, err := parseAttempts(getenv("NETWORK_RETRY_ATTEMPTS"))
	if err != nil {
		return Config{}, err
	}

	return Config{
		UpstreamBaseURL:      upstream,
		ListenAddr:           listenAddr,
		APIKeys:              apiKeys,
		LogLevel:             logLevel,
		NetworkRetryAttempts: attempts,
	}, nil
}

// ValidateRuntime validates desktop-editable settings without requiring an API
// key. The caller separately verifies that an eligible in-memory key exists
// before starting the gateway.
func ValidateRuntime(cfg Config) error {
	if _, err := validateUpstreamURL(cfg.UpstreamBaseURL); err != nil {
		return err
	}
	if err := validateListenAddr(cfg.ListenAddr); err != nil {
		return err
	}
	switch cfg.LogLevel {
	case slog.LevelDebug, slog.LevelInfo, slog.LevelWarn, slog.LevelError:
	default:
		return fmt.Errorf("LOG_LEVEL must be debug, info, warn, or error")
	}
	if cfg.NetworkRetryAttempts < 1 || cfg.NetworkRetryAttempts > maxAttempts {
		return fmt.Errorf("NETWORK_RETRY_ATTEMPTS must be an integer in the range 1..3")
	}
	return nil
}

func validateUpstreamURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() || u.Host == "" || u.Opaque != "" {
		return "", fmt.Errorf("UPSTREAM_BASE_URL must be an absolute HTTP or HTTPS URL")
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return "", fmt.Errorf("UPSTREAM_BASE_URL must use HTTP(S) and omit userinfo, query, and fragment")
	}
	if u.Hostname() == "" {
		return "", fmt.Errorf("UPSTREAM_BASE_URL must include a valid host")
	}
	if port := u.Port(); port != "" {
		portNumber, err := strconv.Atoi(port)
		if err != nil || portNumber < 1 || portNumber > 65535 {
			return "", fmt.Errorf("UPSTREAM_BASE_URL must use a valid port")
		}
	}
	return strings.TrimRight(u.String(), "/"), nil
}

func parseAPIKeys(raw string) ([]string, error) {
	if raw == "" {
		return nil, fmt.Errorf("UPSTREAM_API_KEYS_JSON is required and must be a JSON array of keys")
	}
	var parsed []string
	decoder := json.NewDecoder(strings.NewReader(raw))
	if err := decoder.Decode(&parsed); err != nil || parsed == nil {
		return nil, fmt.Errorf("UPSTREAM_API_KEYS_JSON must be a non-empty JSON array of strings")
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("UPSTREAM_API_KEYS_JSON must contain exactly one JSON value")
	}

	if len(parsed) == 0 {
		return nil, fmt.Errorf("UPSTREAM_API_KEYS_JSON must contain at least one key")
	}
	seen := make(map[string]struct{}, len(parsed))
	for _, key := range parsed {
		if strings.TrimSpace(key) == "" || strings.TrimSpace(key) != key {
			return nil, fmt.Errorf("UPSTREAM_API_KEYS_JSON contains an empty or whitespace-padded key")
		}
		for _, r := range key {
			if unicode.IsControl(r) {
				return nil, fmt.Errorf("UPSTREAM_API_KEYS_JSON contains a key with control characters")
			}
		}
		if _, ok := seen[key]; ok {
			return nil, fmt.Errorf("UPSTREAM_API_KEYS_JSON must not contain duplicate keys")
		}
		seen[key] = struct{}{}
	}
	return parsed, nil
}

func validateListenAddr(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("LISTEN_ADDR must be a loopback IP address and port")
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("LISTEN_ADDR must be a loopback IP address")
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		return fmt.Errorf("LISTEN_ADDR must use a port in the range 1..65535")
	}
	return nil
}

func parseLogLevel(raw string) (slog.Level, error) {
	if raw == "" {
		raw = defaultLogLevel
	}
	switch strings.ToLower(raw) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("LOG_LEVEL must be debug, info, warn, or error")
	}
}

func parseAttempts(raw string) (int, error) {
	if raw == "" {
		return defaultAttempts, nil
	}
	attempts, err := strconv.Atoi(raw)
	if err != nil || attempts < 1 || attempts > maxAttempts {
		return 0, fmt.Errorf("NETWORK_RETRY_ATTEMPTS must be an integer in the range 1..3")
	}
	return attempts, nil
}
