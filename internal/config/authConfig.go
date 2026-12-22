package config

import (
	"errors"
	"fmt"
	"time"
)

const minJWTSecretLen = 32

type AuthConfig struct {
	JwtSecret       []byte        `mapstructure:"jwt_secret"`
	AccessTokenTTL  time.Duration `mapstructure:"access_token_ttl"`
	RefreshTokenTTL time.Duration `mapstructure:"refresh_token_ttl"`
}

func (c AuthConfig) Validate() error {
	var errs []error
	if len(c.JwtSecret) < minJWTSecretLen {
		// Never include the secret itself, only its length.
		errs = append(errs, fmt.Errorf("auth.jwt_secret must be at least %d bytes, got %d (set APP_AUTH_JWT_SECRET)", minJWTSecretLen, len(c.JwtSecret)))
	}
	errs = append(errs,
		validateDuration("auth.access_token_ttl", c.AccessTokenTTL),
		validateDuration("auth.refresh_token_ttl", c.RefreshTokenTTL),
	)
	if c.AccessTokenTTL >= c.RefreshTokenTTL {
		errs = append(errs, errors.New("auth.access_token_ttl must be shorter than auth.refresh_token_ttl"))
	}
	return errors.Join(errs...)
}
