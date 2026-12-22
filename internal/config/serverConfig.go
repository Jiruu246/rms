package config

import (
	"errors"
	"fmt"
	"time"
)

type ServerConfig struct {
	Port            int           `mapstructure:"port"`
	ReadTimeout     time.Duration `mapstructure:"read_timeout"`
	WriteTimeout    time.Duration `mapstructure:"write_timeout"`
	ShutdownTimeout time.Duration `mapstructure:"shutdown_timeout"`
	AllowedOrigins  []string      `mapstructure:"allowed_origins"`
}

func (c ServerConfig) Validate() error {
	var errs []error
	if c.Port < 1 || c.Port > 65535 {
		errs = append(errs, fmt.Errorf("server.port %d must be between 1 and 65535", c.Port))
	}
	errs = append(errs,
		validateDuration("server.read_timeout", c.ReadTimeout),
		validateDuration("server.write_timeout", c.WriteTimeout),
		validateDuration("server.shutdown_timeout", c.ShutdownTimeout),
	)
	for _, origin := range c.AllowedOrigins {
		if origin == "*" {
			errs = append(errs, errors.New("server.allowed_origins must not contain *: list origins explicitly (cookie auth needs credentials, which a wildcard can't allow)"))
		}
	}
	return errors.Join(errs...)
}

func validateDuration(key string, d time.Duration) error {
	if d < time.Second {
		return fmt.Errorf("%s must be at least 1s, got %v (did you forget a unit, e.g. 15s?)", key, d)
	}
	return nil
}
