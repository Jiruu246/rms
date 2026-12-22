package config

import (
	"errors"
	"net/url"
	"time"
)

type R2Config struct {
	AccountID       string `mapstructure:"account_id"`
	AccessKeyID     string `mapstructure:"access_key_id"`
	SecretAccessKey string `mapstructure:"secret_access_key"`
	BucketName      string `mapstructure:"bucket_name"`

	PublicBaseURL string `mapstructure:"public_base_url"`

	MaxGrantExpiry time.Duration `mapstructure:"max_grant_expiry"`

	UploadGrantExpiry time.Duration `mapstructure:"upload_grant_expiry"`
}

func (cfg R2Config) Validate() error {
	if cfg.AccountID == "" {
		return errors.New("r2: account id must not be empty")
	}
	if cfg.AccessKeyID == "" {
		return errors.New("r2: access key id must not be empty")
	}
	if cfg.SecretAccessKey == "" {
		return errors.New("r2: secret access key must not be empty")
	}
	if cfg.BucketName == "" {
		return errors.New("r2: bucket name must not be empty")
	}
	if cfg.MaxGrantExpiry <= 0 {
		return errors.New("r2: max grant expiry must be positive")
	}
	if cfg.UploadGrantExpiry <= 0 {
		return errors.New("r2: upload grant expiry must be positive")
	}
	if cfg.PublicBaseURL != "" {
		u, err := url.Parse(cfg.PublicBaseURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return errors.New("r2: public base url must be an absolute http(s) url, e.g. https://pub-xxx.r2.dev")
		}
	}
	return nil
}
