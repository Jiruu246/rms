package config

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
)

type CookieConfig struct {
	Secure   bool          `mapstructure:"secure"`
	SameSite http.SameSite `mapstructure:"samesite"`
}

func (c CookieConfig) Validate() error {
	// Browsers reject SameSite=None cookies that are not also Secure.
	if c.SameSite == http.SameSiteNoneMode && !c.Secure {
		return errors.New("cookie.samesite none requires cookie.secure true")
	}
	return nil
}

func stringToSameSiteHook(from, to reflect.Type, data any) (any, error) {
	if from.Kind() != reflect.String || to != reflect.TypeFor[http.SameSite]() {
		return data, nil
	}
	switch value := strings.ToLower(strings.TrimSpace(data.(string))); value {
	case "lax":
		return http.SameSiteLaxMode, nil
	case "strict":
		return http.SameSiteStrictMode, nil
	case "none":
		return http.SameSiteNoneMode, nil
	default:
		return nil, fmt.Errorf("cookie.samesite %q must be one of lax, strict, none", value)
	}
}
