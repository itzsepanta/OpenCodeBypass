package config

import (
	"log/slog"
	"strings"
	"testing"
)

func validEnv() map[string]string {
	return map[string]string{
		"UPSTREAM_BASE_URL":      "https://api.example.test/prefix",
		"UPSTREAM_API_KEYS_JSON": `["test-key-one","test-key-two"]`,
	}
}

func TestLoadFromEnvDefaults(t *testing.T) {
	env := validEnv()
	cfg, err := LoadFromEnv(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ListenAddr != "127.0.0.1:3000" || cfg.LogLevel != slog.LevelInfo || cfg.NetworkRetryAttempts != 2 || len(cfg.APIKeys) != 2 || cfg.UpstreamBaseURL != env["UPSTREAM_BASE_URL"] {
		t.Fatal("configuration does not match documented defaults")
	}
}

func TestLoadFromEnvExplicit(t *testing.T) {
	env := validEnv()
	env["LISTEN_ADDR"] = "[::1]:4000"
	env["LOG_LEVEL"] = "debug"
	env["NETWORK_RETRY_ATTEMPTS"] = "3"
	cfg, err := LoadFromEnv(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ListenAddr != "[::1]:4000" || cfg.LogLevel != slog.LevelDebug || cfg.NetworkRetryAttempts != 3 {
		t.Fatal("explicit configuration was ignored")
	}
}

func TestLoadFromEnvRejectsInvalidConfig(t *testing.T) {
	cases := []struct{ setting, value string }{
		{"UPSTREAM_BASE_URL", ""},
		{"UPSTREAM_BASE_URL", "/relative"},
		{"UPSTREAM_BASE_URL", "ftp://example.test"},
		{"UPSTREAM_BASE_URL", "https://u@example.test"},
		{"UPSTREAM_BASE_URL", "http://"},
		{"UPSTREAM_BASE_URL", "https://example.test?key=secret-must-not-appear"},
		{"UPSTREAM_BASE_URL", "https://example.test#secret-must-not-appear"},
		{"UPSTREAM_BASE_URL", "https://example.test:99999"},
		{"UPSTREAM_API_KEYS_JSON", ""},
		{"UPSTREAM_API_KEYS_JSON", `["secret-must-not-appear",`},
		{"UPSTREAM_API_KEYS_JSON", `["key"] trailing`},
		{"UPSTREAM_API_KEYS_JSON", `["key"] []`},
		{"UPSTREAM_API_KEYS_JSON", `[]`},
		{"UPSTREAM_API_KEYS_JSON", `null`},
		{"UPSTREAM_API_KEYS_JSON", `[null]`},
		{"UPSTREAM_API_KEYS_JSON", `[""]`},
		{"UPSTREAM_API_KEYS_JSON", `["  "]`},
		{"UPSTREAM_API_KEYS_JSON", `["with\r\ninjection"]`},
		{"UPSTREAM_API_KEYS_JSON", `["duplicate","duplicate"]`},
		{"LISTEN_ADDR", "0.0.0.0:3000"},
		{"LISTEN_ADDR", ":3000"},
		{"LISTEN_ADDR", "[::]:3000"},
		{"LISTEN_ADDR", "192.168.1.2:3000"},
		{"LISTEN_ADDR", "localhost:3000"},
		{"LISTEN_ADDR", "127.0.0.1:0"},
		{"LISTEN_ADDR", "127.0.0.1:65536"},
		{"LISTEN_ADDR", "127.0.0.1:http"},
		{"LOG_LEVEL", "info+1"},
		{"LOG_LEVEL", "secret-must-not-appear"},
		{"NETWORK_RETRY_ATTEMPTS", "0"},
		{"NETWORK_RETRY_ATTEMPTS", "4"},
		{"NETWORK_RETRY_ATTEMPTS", "secret-must-not-appear"},
	}
	for _, tc := range cases {
		t.Run(tc.setting+"/"+tc.value, func(t *testing.T) {
			env := validEnv()
			env[tc.setting] = tc.value
			_, err := LoadFromEnv(func(k string) string { return env[k] })
			if err == nil {
				t.Fatal("invalid setting was accepted")
			}
			if !strings.Contains(err.Error(), tc.setting) || strings.Contains(err.Error(), "secret-must-not-appear") {
				t.Fatalf("unsafe or unhelpful error: %v", err)
			}
		})
	}
}

func TestValidateRuntimeConfigDoesNotRequireKeys(t *testing.T) {
	cfg := Config{
		UpstreamBaseURL:      "https://api.example.test/v1",
		ListenAddr:           "127.0.0.1:43125",
		LogLevel:             slog.LevelInfo,
		NetworkRetryAttempts: 2,
	}
	if err := ValidateRuntime(cfg); err != nil {
		t.Fatalf("ValidateRuntime() rejected valid desktop settings without keys: %v", err)
	}
}

func TestValidateRuntimeConfigRejectsNonLoopbackAndInvalidSettings(t *testing.T) {
	cases := []Config{
		{UpstreamBaseURL: "https://api.example.test/v1", ListenAddr: "0.0.0.0:43125", LogLevel: slog.LevelInfo, NetworkRetryAttempts: 2},
		{UpstreamBaseURL: "ftp://api.example.test", ListenAddr: "127.0.0.1:43125", LogLevel: slog.LevelInfo, NetworkRetryAttempts: 2},
		{UpstreamBaseURL: "https://api.example.test/v1", ListenAddr: "127.0.0.1:43125", LogLevel: slog.LevelInfo, NetworkRetryAttempts: 4},
	}
	for _, cfg := range cases {
		if err := ValidateRuntime(cfg); err == nil {
			t.Errorf("ValidateRuntime(%+v) accepted invalid settings", cfg)
		}
	}
}
