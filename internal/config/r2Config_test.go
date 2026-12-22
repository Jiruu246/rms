package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestR2Config_Validate(t *testing.T) {
	valid := func() R2Config {
		return R2Config{
			AccountID:         "acct-123",
			AccessKeyID:       "key-id",
			SecretAccessKey:   "key-secret",
			BucketName:        "media",
			MaxGrantExpiry:    15 * time.Minute,
			UploadGrantExpiry: 15 * time.Minute,
		}
	}

	tests := []struct {
		name    string
		mutate  func(*R2Config)
		wantErr bool
	}{
		{name: "valid", mutate: func(c *R2Config) {}, wantErr: false},
		{name: "valid without public base url", mutate: func(c *R2Config) { c.PublicBaseURL = "" }, wantErr: false},
		{name: "valid public base url", mutate: func(c *R2Config) { c.PublicBaseURL = "https://pub-abc.r2.dev" }, wantErr: false},
		{name: "public base url without scheme", mutate: func(c *R2Config) { c.PublicBaseURL = "pub-abc.r2.dev" }, wantErr: true},
		{name: "empty account id", mutate: func(c *R2Config) { c.AccountID = "" }, wantErr: true},
		{name: "empty access key id", mutate: func(c *R2Config) { c.AccessKeyID = "" }, wantErr: true},
		{name: "empty secret access key", mutate: func(c *R2Config) { c.SecretAccessKey = "" }, wantErr: true},
		{name: "empty bucket name", mutate: func(c *R2Config) { c.BucketName = "" }, wantErr: true},
		{name: "zero max grant expiry", mutate: func(c *R2Config) { c.MaxGrantExpiry = 0 }, wantErr: true},
		{name: "negative max grant expiry", mutate: func(c *R2Config) { c.MaxGrantExpiry = -time.Second }, wantErr: true},
		{name: "zero upload grant expiry", mutate: func(c *R2Config) { c.UploadGrantExpiry = 0 }, wantErr: true},
		{name: "negative upload grant expiry", mutate: func(c *R2Config) { c.UploadGrantExpiry = -time.Second }, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := valid()
			tt.mutate(&cfg)

			err := cfg.Validate()
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}
