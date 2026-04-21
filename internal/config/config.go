package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Gateway GatewayConfig `yaml:"gateway"`
	Agents  []Agent       `yaml:"agents"`
	Channels []Channel    `yaml:"channels"`
	Cron    []CronJob     `yaml:"cron"`
	Tools   []Tool        `yaml:"tools"`
}

type GatewayConfig struct {
	Port  string `yaml:"port"`
	Bind  string `yaml:"bind"`
	Token string `yaml:"token"`
	UI    bool   `yaml:"ui"`
}

type Agent struct {
	Name        string            `yaml:"name"`
	Model       string            `yaml:"model"`
	Provider    string            `yaml:"provider"`
	APIKey      string            `yaml:"apiKey"`
	BaseURL     string            `yaml:"baseUrl"`
	System      string            `yaml:"system"`
	Temperature float64           `yaml:"temperature"`
	MaxTokens   int               `yaml:"maxTokens"`
	Tools       []string          `yaml:"tools"`
	Env         map[string]string `yaml:"env"`
}

type Channel struct {
	Type    string `yaml:"type"`    // webchat, telegram, discord
	Name    string `yaml:"name"`
	Token   string `yaml:"token"`
	Enabled bool   `yaml:"enabled"`
}

type CronJob struct {
	Name     string `yaml:"name"`
	Schedule string `yaml:"schedule"`
	Agent    string `yaml:"agent"`
	Message  string `yaml:"message"`
	Channel  string `yaml:"channel"`
	Enabled  bool   `yaml:"enabled"`
}

type Tool struct {
	Name    string `yaml:"name"`
	Command string `yaml:"command"`
	Args    []string `yaml:"args"`
}

func Load(path string) (*Config, error) {
	if path == "" {
		path = defaultConfigPath()
	}

	cfg := &Config{
		Gateway: GatewayConfig{
			Port: "3000",
			Bind: "127.0.0.1",
			UI:   true,
		},
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			// Return default config if file doesn't exist
			return cfg, nil
		}
		return nil, fmt.Errorf("reading config: %w", err)
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}

	substituteEnvInConfig(cfg)

	return cfg, nil
}

func defaultConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "config.yaml"
	}
	return filepath.Join(home, ".microclaw", "config.yaml")
}
