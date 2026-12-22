package config

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCookieConfig_Validate(t *testing.T) {
	tests := []struct {
		name    string
		cfg     CookieConfig
		wantErr bool
	}{
		{name: "lax insecure", cfg: CookieConfig{SameSite: http.SameSiteLaxMode}},
		{name: "strict secure", cfg: CookieConfig{Secure: true, SameSite: http.SameSiteStrictMode}},
		{name: "none secure", cfg: CookieConfig{Secure: true, SameSite: http.SameSiteNoneMode}},
		{name: "none insecure", cfg: CookieConfig{SameSite: http.SameSiteNoneMode}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cfg.Validate()
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}
