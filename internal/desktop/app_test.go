package desktop

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSnapshotEmitterFollowsServiceLifetimeAndMasksSecrets(t *testing.T) {
	snapshots := make(chan Snapshot, 8)
	app := NewAppWithSnapshotEmitter(func(snapshot Snapshot) { snapshots <- snapshot })
	if _, err := app.AddKey("before-startup-key"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-snapshots:
		t.Fatal("emitted before the service started")
	default:
	}
	app.Startup(context.Background())
	t.Cleanup(func() { app.Shutdown(context.Background()) })
	<-snapshots // Initial service snapshot.
	const secret = "private-event-key"
	if _, err := app.AddKey(secret); err != nil {
		t.Fatal(err)
	}
	var snapshot Snapshot
	timeout := time.After(time.Second)
	for len(snapshot.Keys) != 2 {
		select {
		case snapshot = <-snapshots:
		case <-timeout:
			t.Fatal("key update snapshot was not delivered")
		}
	}
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Keys) != 2 || strings.Contains(string(encoded), secret) {
		t.Fatal("event did not contain both masked key records")
	}
	app.Shutdown(context.Background())
	if _, err := app.AddKey("after-shutdown-key"); err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case snapshot := <-snapshots:
			if len(snapshot.Keys) == 3 {
				t.Fatal("emitted after the service stopped")
			}
		default:
			return
		}
	}
}

func TestDesktopBindingsNeverExposeAPIKeySecrets(t *testing.T) {
	app := NewApp()
	const secret = "private-upstream-key-value"
	if _, err := app.AddKey(secret); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(app.GetSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), secret) || strings.Contains(string(encoded), "Authorization") {
		t.Fatalf("snapshot contains sensitive data: %s", encoded)
	}
	if !strings.Contains(string(encoded), "****") {
		t.Fatalf("masked key missing from safe snapshot: %s", encoded)
	}
}

func TestGatewayStartStopAndLoopbackRequest(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer desktop-test-key" {
			t.Errorf("upstream authorization = %q", got)
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	app := NewApp()
	app.settings.UpstreamBaseURL = upstream.URL
	app.settings.ListenAddr = freeLoopbackAddr(t)
	if _, err := app.AddKey("desktop-test-key"); err != nil {
		t.Fatal(err)
	}
	if err := app.StartGateway(); err != nil {
		t.Fatal(err)
	}
	address := app.GetSnapshot().Gateway.Address
	response, err := http.Get("http://" + address + "/v1/models?token=must-not-be-logged")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("gateway response = %d, want 200", response.StatusCode)
	}
	if got := app.GetSnapshot().Metrics.TotalRequests; got != 1 {
		t.Fatalf("request count = %d, want 1", got)
	}
	if err := app.StopGateway(); err != nil {
		t.Fatal(err)
	}
	if app.GetSnapshot().Gateway.Running {
		t.Fatal("gateway remained running after StopGateway")
	}
}

func TestUpdateSettingsBindFailureLeavesRunningGatewayUntouched(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) }))
	defer upstream.Close()
	app := NewApp()
	app.settings.UpstreamBaseURL = upstream.URL
	app.settings.ListenAddr = freeLoopbackAddr(t)
	if _, err := app.AddKey("desktop-test-key"); err != nil {
		t.Fatal(err)
	}
	if err := app.StartGateway(); err != nil {
		t.Fatal(err)
	}
	defer app.StopGateway()
	original := app.GetSnapshot().Gateway.Address
	blocked, err := net.Listen("tcp", freeLoopbackAddr(t))
	if err != nil {
		t.Fatal(err)
	}
	defer blocked.Close()
	candidate := app.GetSnapshot().Settings
	candidate.ListenAddr = blocked.Addr().String()
	candidate.UpstreamBaseURL = "https://changed.example.test/v1"
	if err := app.UpdateSettings(candidate); err == nil {
		t.Fatal("UpdateSettings succeeded despite an occupied listener")
	}
	snapshot := app.GetSnapshot()
	if snapshot.Gateway.Address != original || snapshot.Settings.UpstreamBaseURL != upstream.URL || !snapshot.Gateway.Running {
		t.Fatalf("failed settings update changed active config: %+v", snapshot)
	}
	response, err := http.Get("http://" + original + "/v1/models")
	if err != nil {
		t.Fatalf("original listener is no longer available: %v", err)
	}
	response.Body.Close()
}

func TestStartGatewayRequiresConfiguredUpstreamAndActiveKey(t *testing.T) {
	app := NewApp()
	if err := app.StartGateway(); err == nil {
		t.Fatal("gateway started without configured upstream")
	}
	app.settings.UpstreamBaseURL = "https://api.example.test/v1"
	if err := app.StartGateway(); err == nil {
		t.Fatal("gateway started without an active key")
	}
}

func freeLoopbackAddr(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	return address
}
