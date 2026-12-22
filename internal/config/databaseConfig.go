package config

import (
	"errors"
	"net/url"
)

type DatabaseConfig struct {
	URL string `mapstructure:"url"`
}

func (c DatabaseConfig) Validate() error {
	if c.URL == "" {
		return errors.New("database.url must not be empty (set APP_DATABASE_URL)")
	}
	// Don't echo the parse error or the URL: either may contain the password.
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Host == "" {
		return errors.New("database.url must be a valid postgres:// URL (is the password URL-encoded?)")
	}
	return nil
}
