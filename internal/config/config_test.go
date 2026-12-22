package config

import (
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// isolateEnv blanks every APP_* key Config binds, so values exported in the
// developer's shell can't leak into a test. viper treats an empty env var as
// unset.
func isolateEnv(t *testing.T) {
	t.Helper()
	for _, key := range resolveConfigKeys(reflect.TypeFor[Config](), "") {
		t.Setenv(envPrefix+"_"+strings.ToUpper(strings.ReplaceAll(key, ".", "_")), "")
	}
}

// setSecrets sets every env-only value the server requires.
func setSecrets(t *testing.T) {
	t.Helper()
	t.Setenv("APP_AUTH_JWT_SECRET", strings.Repeat("s", minJWTSecretLen))
	t.Setenv("APP_DATABASE_URL", "postgres://user:p%40ss@db:5432/rms")
	t.Setenv("APP_R2_ACCOUNT_ID", "acct")
	t.Setenv("APP_R2_ACCESS_KEY_ID", "key-id")
	t.Setenv("APP_R2_SECRET_ACCESS_KEY", "key-secret")
	t.Setenv("APP_R2_BUCKET_NAME", "media")
}

// writeConfigs writes a configs/ directory with the given files to a temp dir.
func writeConfigs(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	}
	return dir
}

// TestLoad_RepoConfigs guards the real configs/*.yaml: each environment must
// decode against Config (no unknown keys, valid types) and pass validation
// once secrets are supplied.
func TestLoad_RepoConfigs(t *testing.T) {
	for _, env := range []Environment{EnvDev, EnvTest, EnvProd} {
		t.Run(string(env), func(t *testing.T) {
			isolateEnv(t)
			setSecrets(t)

			cfg, err := load(testConfigDir(), env)
			require.NoError(t, err)
			require.NoError(t, cfg.Validate())
			require.Equal(t, env, cfg.Env)
		})
	}
}

func TestLoad_LayeringAndDecoding(t *testing.T) {
	isolateEnv(t)
	setSecrets(t)

	cfg, err := load(testConfigDir(), EnvProd)
	require.NoError(t, err)

	// base.yaml
	require.Equal(t, 8080, cfg.Server.Port)
	require.Equal(t, 15*time.Second, cfg.Server.ReadTimeout)
	require.Equal(t, 168*time.Hour, cfg.Auth.RefreshTokenTTL)
	require.Equal(t, 15*time.Minute, cfg.R2.MaxGrantExpiry)
	// prod.yaml overrides base.yaml
	require.Equal(t, "warn", cfg.Log.Level)
	require.Equal(t, 15*time.Minute, cfg.Auth.AccessTokenTTL)
	require.True(t, cfg.Cookie.Secure)
	require.Equal(t, http.SameSiteStrictMode, cfg.Cookie.SameSite)
	// env-only keys
	require.Equal(t, "postgres://user:p%40ss@db:5432/rms", cfg.Database.URL)
	require.Equal(t, "key-secret", cfg.R2.SecretAccessKey)
}

func TestLoad_EnvOverridesYAML(t *testing.T) {
	isolateEnv(t)
	t.Setenv("APP_SERVER_PORT", "9090")
	t.Setenv("APP_AUTH_ACCESS_TOKEN_TTL", "5m")
	t.Setenv("APP_COOKIE_SECURE", "true")
	t.Setenv("APP_COOKIE_SAMESITE", "None")

	cfg, err := load(testConfigDir(), EnvDev)
	require.NoError(t, err)

	require.Equal(t, 9090, cfg.Server.Port)
	require.Equal(t, 5*time.Minute, cfg.Auth.AccessTokenTTL)
	require.True(t, cfg.Cookie.Secure)
	require.Equal(t, http.SameSiteNoneMode, cfg.Cookie.SameSite)
}

func TestLoad_JWTSecretWithCommaIsNotSplit(t *testing.T) {
	isolateEnv(t)
	secret := "abc,def,ghi-0123456789-0123456789"
	t.Setenv("APP_AUTH_JWT_SECRET", secret)

	cfg, err := load(testConfigDir(), EnvDev)
	require.NoError(t, err)
	require.Equal(t, []byte(secret), cfg.Auth.JwtSecret)
}

func TestLoad_AllowedOriginsFromEnv(t *testing.T) {
	isolateEnv(t)
	t.Setenv("APP_SERVER_ALLOWED_ORIGINS", " https://a.example.com, https://b.example.com ,")

	cfg, err := load(testConfigDir(), EnvDev)
	require.NoError(t, err)
	require.Equal(t, []string{"https://a.example.com", "https://b.example.com"}, cfg.Server.AllowedOrigins)
}

func TestLoad_FileErrors(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
	}{
		{name: "missing base", files: map[string]string{"dev.yaml": "log:\n  level: debug\n"}},
		{name: "missing overlay", files: map[string]string{"base.yaml": "server:\n  port: 1234\n"}},
		{name: "invalid overlay yaml", files: map[string]string{
			"base.yaml": "server:\n  port: 1234\n",
			"dev.yaml":  "log: [unclosed\n",
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateEnv(t)
			dir := writeConfigs(t, tt.files)

			_, err := load(dir, EnvDev)
			require.Error(t, err)
		})
	}
}

func TestLoad_DecodeErrors(t *testing.T) {
	tests := []struct {
		name string
		base string
	}{
		{name: "unknown key", base: "server:\n  prot: 8080\n"},
		{name: "unknown section", base: "servr:\n  port: 8080\n"},
		{name: "invalid samesite", base: "cookie:\n  samesite: stirct\n"},
		{name: "invalid duration", base: "server:\n  read_timeout: fifteen\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateEnv(t)
			dir := writeConfigs(t, map[string]string{
				"base.yaml": tt.base,
				"dev.yaml":  "log:\n  level: debug\n",
			})

			_, err := load(dir, EnvDev)
			require.ErrorContains(t, err, "failed to decode config")
		})
	}
}

func TestResolveEnv(t *testing.T) {
	tests := []struct {
		raw     string
		want    Environment
		wantErr bool
	}{
		{raw: "dev", want: EnvDev},
		{raw: " PROD ", want: EnvProd},
		{raw: "test", want: EnvTest},
		{raw: "", wantErr: true},
		{raw: "production", wantErr: true},
		{raw: "staging", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			t.Setenv("APP_ENV", tt.raw)

			got, err := resolveEnv()
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestConfig_Validate(t *testing.T) {
	valid := func() Config {
		return Config{
			Env: EnvProd,
			Server: ServerConfig{
				Port:            8080,
				ReadTimeout:     15 * time.Second,
				WriteTimeout:    15 * time.Second,
				ShutdownTimeout: 15 * time.Second,
				AllowedOrigins:  []string{"https://app.example.com"},
			},
			Log: LogConfig{Level: "info"},
			Auth: AuthConfig{
				JwtSecret:       []byte(strings.Repeat("s", minJWTSecretLen)),
				AccessTokenTTL:  15 * time.Minute,
				RefreshTokenTTL: 168 * time.Hour,
			},
			Cookie:   CookieConfig{Secure: true, SameSite: http.SameSiteStrictMode},
			Database: DatabaseConfig{URL: "postgres://user:pass@db:5432/rms"},
			R2: R2Config{
				AccountID:         "acct",
				AccessKeyID:       "key-id",
				SecretAccessKey:   "key-secret",
				BucketName:        "media",
				MaxGrantExpiry:    15 * time.Minute,
				UploadGrantExpiry: 15 * time.Minute,
			},
		}
	}

	tests := []struct {
		name    string
		mutate  func(*Config)
		wantErr bool
	}{
		{name: "valid", mutate: func(c *Config) {}},
		{name: "insecure cookie and no origins", mutate: func(c *Config) {
			c.Cookie.Secure = false
			c.Server.AllowedOrigins = nil
		}},
		{name: "port zero", mutate: func(c *Config) { c.Server.Port = 0 }, wantErr: true},
		{name: "unitless timeout (15ns)", mutate: func(c *Config) { c.Server.ReadTimeout = 15 }, wantErr: true},
		{name: "unknown log level", mutate: func(c *Config) { c.Log.Level = "verbose" }, wantErr: true},
		{name: "missing jwt secret", mutate: func(c *Config) { c.Auth.JwtSecret = nil }, wantErr: true},
		{name: "short jwt secret", mutate: func(c *Config) { c.Auth.JwtSecret = []byte("short") }, wantErr: true},
		{name: "access ttl not shorter than refresh", mutate: func(c *Config) { c.Auth.AccessTokenTTL = c.Auth.RefreshTokenTTL }, wantErr: true},
		{name: "missing database url", mutate: func(c *Config) { c.Database.URL = "" }, wantErr: true},
		{name: "non-postgres database url", mutate: func(c *Config) { c.Database.URL = "mysql://db/rms" }, wantErr: true},
		{name: "missing r2 bucket", mutate: func(c *Config) { c.R2.BucketName = "" }, wantErr: true},
		{name: "wildcard origin", mutate: func(c *Config) { c.Server.AllowedOrigins = []string{"*"} }, wantErr: true},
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

func TestDatabaseConfig_ValidateDoesNotLeakPassword(t *testing.T) {
	err := DatabaseConfig{URL: "postgres://user:hunter2@db:5432/rms\x7f"}.Validate()
	require.Error(t, err)
	require.NotContains(t, err.Error(), "hunter2")
}
