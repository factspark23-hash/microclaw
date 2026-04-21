package config

import (
	"fmt"
	"net/url"
	"strings"
)

type ValidationError struct {
	Field   string
	Message string
}

func (e ValidationError) Error() string {
	return fmt.Sprintf("%s: %s", e.Field, e.Message)
}

// Validate checks config for obvious problems
func (c *Config) Validate() []ValidationError {
	var errs []ValidationError

	// Gateway
	if c.Gateway.Port == "" {
		errs = append(errs, ValidationError{"gateway.port", "port is required"})
	}

	// Agents
	seenNames := map[string]bool{}
	for i, a := range c.Agents {
		prefix := fmt.Sprintf("agents[%d]", i)

		if a.Name == "" {
			errs = append(errs, ValidationError{prefix + ".name", "name is required"})
		}
		if seenNames[a.Name] {
			errs = append(errs, ValidationError{prefix + ".name", fmt.Sprintf("duplicate agent name: %s", a.Name)})
		}
		seenNames[a.Name] = true

		if a.Model == "" {
			errs = append(errs, ValidationError{prefix + ".model", "model is required"})
		}

		if a.BaseURL != "" {
			if _, err := url.Parse(a.BaseURL); err != nil {
				errs = append(errs, ValidationError{prefix + ".baseUrl", "invalid URL: " + err.Error()})
			}
		}

		if a.Temperature < 0 || a.Temperature > 2 {
			errs = append(errs, ValidationError{prefix + ".temperature", "must be between 0 and 2"})
		}

		if a.MaxTokens < 0 {
			errs = append(errs, ValidationError{prefix + ".maxTokens", "must be >= 0"})
		}
	}

	// Channels
	seenChannels := map[string]bool{}
	for i, ch := range c.Channels {
		prefix := fmt.Sprintf("channels[%d]", i)

		if ch.Type == "" {
			errs = append(errs, ValidationError{prefix + ".type", "type is required"})
		}
		validTypes := map[string]bool{"webchat": true, "telegram": true, "discord": true}
		if !validTypes[ch.Type] {
			errs = append(errs, ValidationError{prefix + ".type", fmt.Sprintf("unknown type: %s (valid: webchat, telegram, discord)", ch.Type)})
		}
		if ch.Name == "" {
			errs = append(errs, ValidationError{prefix + ".name", "name is required"})
		}
		key := ch.Type + ":" + ch.Name
		if seenChannels[key] {
			errs = append(errs, ValidationError{prefix + ".name", fmt.Sprintf("duplicate channel: %s", key)})
		}
		seenChannels[key] = true
	}

	// Cron
	for i, j := range c.Cron {
		prefix := fmt.Sprintf("cron[%d]", i)

		if j.Name == "" {
			errs = append(errs, ValidationError{prefix + ".name", "name is required"})
		}
		if j.Schedule == "" {
			errs = append(errs, ValidationError{prefix + ".schedule", "schedule is required"})
		}
		if j.Message == "" {
			errs = append(errs, ValidationError{prefix + ".message", "message is required"})
		}
		// Validate agent reference
		if j.Agent != "" {
			found := false
			for _, a := range c.Agents {
				if a.Name == j.Agent {
					found = true
					break
				}
			}
			if !found {
				errs = append(errs, ValidationError{prefix + ".agent", fmt.Sprintf("agent %q not found", j.Agent)})
			}
		}
	}

	return errs
}

// FormatErrors returns a human-readable error summary
func FormatErrors(errs []ValidationError) string {
	var b strings.Builder
	for _, e := range errs {
		fmt.Fprintf(&b, "  • %s: %s\n", e.Field, e.Message)
	}
	return b.String()
}
