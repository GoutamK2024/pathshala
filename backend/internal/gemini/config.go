package gemini

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultModel   = "gemini-2.5-flash"
	DefaultTimeout = 30 * time.Second
	MaxTimeout     = 2 * time.Minute

	envAPIKey  = "GEMINI_API_KEY"
	envModel   = "GEMINI_MODEL"
	envTimeout = "GEMINI_REQUEST_TIMEOUT"
)

type Config struct {
	APIKey  string
	Model   string
	Timeout time.Duration
}

func ConfigFromEnv() (Config, error) {
	cfg := Config{
		APIKey:  strings.TrimSpace(os.Getenv(envAPIKey)),
		Model:   strings.TrimSpace(os.Getenv(envModel)),
		Timeout: DefaultTimeout,
	}

	rawTimeout := strings.TrimSpace(os.Getenv(envTimeout))
	if rawTimeout != "" {
		seconds, err := strconv.Atoi(rawTimeout)
		if err != nil {
			return Config{}, fmt.Errorf("%w: %s must be an integer number of seconds: %v", ErrInvalidConfig, envTimeout, err)
		}
		if seconds <= 0 {
			return Config{}, fmt.Errorf("%w: %s must be greater than 0", ErrInvalidConfig, envTimeout)
		}
		cfg.Timeout = time.Duration(seconds) * time.Second
		if cfg.Timeout > MaxTimeout {
			return Config{}, fmt.Errorf("%w: %s must be at most %d seconds", ErrInvalidConfig, envTimeout, int(MaxTimeout/time.Second))
		}
	}

	if cfg.Model == "" {
		cfg.Model = DefaultModel
	}

	return cfg, nil
}

func (c Config) Enabled() bool {
	return strings.TrimSpace(c.APIKey) != "" || strings.TrimSpace(os.Getenv(envModel)) != "" || strings.TrimSpace(os.Getenv(envTimeout)) != ""
}

func (c Config) Validate() error {
	if strings.TrimSpace(c.APIKey) == "" {
		return fmt.Errorf("%w: %s is required", ErrMissingConfig, envAPIKey)
	}
	if strings.TrimSpace(c.Model) == "" {
		return fmt.Errorf("%w: %s must not be empty", ErrInvalidConfig, envModel)
	}
	if c.Timeout <= 0 {
		return fmt.Errorf("%w: request timeout must be greater than 0", ErrInvalidConfig)
	}
	if c.Timeout > MaxTimeout {
		return fmt.Errorf("%w: request timeout must be at most %s", ErrInvalidConfig, MaxTimeout)
	}
	return nil
}
