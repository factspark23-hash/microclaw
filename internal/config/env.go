package config

import (
	"os"
	"regexp"
	"strings"
)

// SubstituteEnv replaces ${VAR} and ${VAR:-default} patterns with env values
func SubstituteEnv(input string) string {
	re := regexp.MustCompile(`\$\{([^}:]+)(?::-([^}]*))?\}`)
	return re.ReplaceAllStringFunc(input, func(match string) string {
		parts := re.FindStringSubmatch(match)
		if len(parts) < 2 {
			return match
		}
		name := parts[1]
		val := os.Getenv(name)
		if val == "" && len(parts) > 2 {
			val = parts[2] // default value
		}
		return val
	})
}

func substituteEnvInConfig(cfg *Config) {
	cfg.Gateway.Token = SubstituteEnv(cfg.Gateway.Token)
	for i := range cfg.Agents {
		cfg.Agents[i].APIKey = SubstituteEnv(cfg.Agents[i].APIKey)
		cfg.Agents[i].BaseURL = SubstituteEnv(cfg.Agents[i].BaseURL)
		for k, v := range cfg.Agents[i].Env {
			cfg.Agents[i].Env[k] = SubstituteEnv(v)
		}
	}
	for i := range cfg.Channels {
		cfg.Channels[i].Token = SubstituteEnv(cfg.Channels[i].Token)
	}
}

// FlattenEnv flattens agent env map into KEY=VAL strings
func FlattenEnv(extra map[string]string) []string {
	env := os.Environ()
	for k, v := range extra {
		env = append(env, k+"="+v)
	}
	return env
}

// MaskSecret masks a secret string, showing only last 4 chars
func MaskSecret(s string) string {
	if len(s) <= 4 {
		return "****"
	}
	return strings.Repeat("*", len(s)-4) + s[len(s)-4:]
}
