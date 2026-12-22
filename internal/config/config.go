package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spf13/viper"
)

const (
	configDir = "configs"
	envPrefix = "APP"
)

type Environment string

const (
	EnvDev  Environment = "dev"
	EnvProd Environment = "prod"
	EnvTest Environment = "test"
)

type Config struct {
	Env      Environment    `mapstructure:"-"`
	Server   ServerConfig   `mapstructure:"server"`
	Log      LogConfig      `mapstructure:"log"`
	Auth     AuthConfig     `mapstructure:"auth"`
	Cookie   CookieConfig   `mapstructure:"cookie"`
	Database DatabaseConfig `mapstructure:"database"`
	R2       R2Config       `mapstructure:"r2"`
}

func Load() (*Config, error) {
	env, err := resolveEnv()
	if err != nil {
		return nil, err
	}
	return load(configDir, env)
}

func LoadTestConfig() (*Config, error) {
	return load(testConfigDir(), EnvTest)
}

func testConfigDir() string {
	_, thisFile, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(thisFile), "..", "..", configDir)
}

func (c *Config) Validate() error {
	return errors.Join(
		c.Server.Validate(),
		c.Log.Validate(),
		c.Auth.Validate(),
		c.Cookie.Validate(),
		c.Database.Validate(),
		c.R2.Validate(),
	)
}

func resolveEnv() (Environment, error) {
	raw := os.Getenv("APP_ENV")
	switch env := Environment(strings.ToLower(strings.TrimSpace(raw))); env {
	case EnvDev, EnvProd, EnvTest:
		return env, nil
	case "":
		return "", errors.New("APP_ENV is required (dev, prod, or test)")
	default:
		return "", fmt.Errorf("APP_ENV %q is not one of dev, prod, test", raw)
	}
}

func load(dir string, env Environment) (*Config, error) {
	configurator, err := readConfigFiles(dir, env)
	if err != nil {
		return nil, err
	}
	bindEnvKeys(configurator)

	cfg := &Config{}

	if err := configurator.UnmarshalExact(cfg, viper.DecodeHook(decodeHook())); err != nil {
		return nil, fmt.Errorf("failed to decode config: %w", err)
	}
	cfg.Env = env
	cfg.normalize()

	return cfg, nil
}

func readConfigFiles(dir string, env Environment) (*viper.Viper, error) {
	configurator := viper.New()
	configurator.SetConfigType("yaml")
	configurator.AddConfigPath(dir)

	configurator.SetConfigName("base")
	if err := configurator.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("failed to read base config: %w", err)
	}

	configurator.SetConfigName(string(env))
	if err := configurator.MergeInConfig(); err != nil {
		return nil, fmt.Errorf("failed to read %s config: %w", env, err)
	}

	return configurator, nil
}

func (c *Config) normalize() {
	c.Server.AllowedOrigins = cleanList(c.Server.AllowedOrigins)
}

func cleanList(items []string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}
