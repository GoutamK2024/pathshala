package gemini

import (
	"errors"
	"os"
	"testing"
	"time"
)

func clearGeminiEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{envAPIKey, envModel, envTimeout} {
		if _, ok := os.LookupEnv(key); ok {
			t.Setenv(key, "")
			os.Unsetenv(key)
		}
	}
}

func TestConfigFromEnvDefaults(t *testing.T) {
	clearGeminiEnv(t)
	t.Setenv(envAPIKey, "test-key")

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv: %v", err)
	}
	if cfg.APIKey != "test-key" {
		t.Fatalf("APIKey = %q", cfg.APIKey)
	}
	if cfg.Model != DefaultModel {
		t.Fatalf("Model = %q, want %q", cfg.Model, DefaultModel)
	}
	if cfg.Timeout != DefaultTimeout {
		t.Fatalf("Timeout = %v, want %v", cfg.Timeout, DefaultTimeout)
	}
}

func TestConfigFromEnvCustomValues(t *testing.T) {
	clearGeminiEnv(t)
	t.Setenv(envAPIKey, "test-key")
	t.Setenv(envModel, "gemini-2.5-pro")
	t.Setenv(envTimeout, "45")

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv: %v", err)
	}
	if cfg.Model != "gemini-2.5-pro" {
		t.Fatalf("Model = %q", cfg.Model)
	}
	if cfg.Timeout != 45*time.Second {
		t.Fatalf("Timeout = %v", cfg.Timeout)
	}
}

func TestConfigFromEnvInvalidTimeout(t *testing.T) {
	tests := []struct {
		name  string
		value string
	}{
		{name: "not integer", value: "abc"},
		{name: "zero", value: "0"},
		{name: "negative", value: "-1"},
		{name: "too large", value: "121"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			clearGeminiEnv(t)
			t.Setenv(envAPIKey, "test-key")
			t.Setenv(envTimeout, tc.value)
			_, err := ConfigFromEnv()
			if !errors.Is(err, ErrInvalidConfig) {
				t.Fatalf("err = %v, want ErrInvalidConfig", err)
			}
		})
	}
}

func TestConfigValidate(t *testing.T) {
	tests := []struct {
		name    string
		cfg     Config
		wantErr error
	}{
		{
			name:    "missing api key",
			cfg:     Config{Model: DefaultModel, Timeout: DefaultTimeout},
			wantErr: ErrMissingConfig,
		},
		{
			name:    "empty model",
			cfg:     Config{APIKey: "k", Model: "", Timeout: DefaultTimeout},
			wantErr: ErrInvalidConfig,
		},
		{
			name:    "zero timeout",
			cfg:     Config{APIKey: "k", Model: DefaultModel, Timeout: 0},
			wantErr: ErrInvalidConfig,
		},
		{
			name:    "timeout too large",
			cfg:     Config{APIKey: "k", Model: DefaultModel, Timeout: MaxTimeout + time.Second},
			wantErr: ErrInvalidConfig,
		},
		{
			name: "valid",
			cfg:  Config{APIKey: "k", Model: DefaultModel, Timeout: DefaultTimeout},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.cfg.Validate()
			if tc.wantErr == nil {
				if err != nil {
					t.Fatalf("Validate: %v", err)
				}
				return
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestConfigEnabled(t *testing.T) {
	clearGeminiEnv(t)
	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv: %v", err)
	}
	if cfg.Enabled() {
		t.Fatal("empty env should not be enabled")
	}

	t.Setenv(envModel, "gemini-2.5-flash")
	cfg, err = ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv: %v", err)
	}
	if !cfg.Enabled() {
		t.Fatal("env model should enable gemini config detection")
	}
}
