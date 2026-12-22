package config

import "fmt"

type LogConfig struct {
	Level string `mapstructure:"level"`
}

func (c LogConfig) Validate() error {
	switch c.Level {
	case "debug", "info", "warn", "error":
		return nil
	default:
		return fmt.Errorf("log.level %q must be one of debug, info, warn, error", c.Level)
	}
}
