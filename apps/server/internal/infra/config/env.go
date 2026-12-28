package config

import (
	"os"
	"strings"
)

func Environ(overrides ...string) []string {
	env := os.Environ()
	for _, override := range overrides {
		key, _, ok := strings.Cut(override, "=")
		if !ok || key == "" {
			continue
		}
		filtered := env[:0]
		for _, item := range env {
			existing, _, _ := strings.Cut(item, "=")
			if strings.EqualFold(existing, key) {
				continue
			}
			filtered = append(filtered, item)
		}
		env = append(filtered, override)
	}
	return env
}

func EnvValue(key string) string {
	return os.Getenv(key)
}
