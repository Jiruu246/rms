package config

import (
	"reflect"
	"strings"

	"github.com/go-viper/mapstructure/v2"
	"github.com/spf13/viper"
)

func bindEnvKeys(v *viper.Viper) {
	for _, key := range resolveConfigKeys(reflect.TypeFor[Config](), "") {
		envName := envPrefix + "_" + strings.ToUpper(strings.ReplaceAll(key, ".", "_"))
		_ = v.BindEnv(key, envName)
	}
}

func resolveConfigKeys(bindingType reflect.Type, prefix string) []string {
	var keys []string
	for i := range bindingType.NumField() {
		field := bindingType.Field(i)
		tag, _, _ := strings.Cut(field.Tag.Get("mapstructure"), ",")

		isKeyIgnored := tag == "" || tag == "-"
		if isKeyIgnored {
			continue
		}

		key := tag
		if prefix != "" {
			key = prefix + "." + tag
		}

		if field.Type.Kind() == reflect.Struct {
			keys = append(keys, resolveConfigKeys(field.Type, key)...)
		} else {
			keys = append(keys, key)
		}
	}
	return keys
}

func decodeHook() mapstructure.DecodeHookFunc {
	return mapstructure.ComposeDecodeHookFunc(
		mapstructure.StringToTimeDurationHookFunc(),
		stringToBytesHook,
		mapstructure.StringToSliceHookFunc(","),
		stringToSameSiteHook,
	)
}

func stringToBytesHook(from, to reflect.Type, data any) (any, error) {
	if from.Kind() != reflect.String || to != reflect.TypeFor[[]byte]() {
		return data, nil
	}
	return []byte(data.(string)), nil
}
