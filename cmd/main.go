package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/microclaw/internal/config"
	"github.com/microclaw/internal/gateway"
)

const version = "0.1.0"

func main() {
	log.SetFlags(log.Ltime | log.Lmsgprefix)
	log.SetPrefix("[microclaw] ")

	if len(os.Args) < 2 {
		printUsage()
		os.Exit(0)
	}

	switch os.Args[1] {
	case "gateway", "start":
		cmdGateway()
	case "init", "setup":
		cmdInit()
	case "config":
		cmdConfig()
	case "status":
		cmdStatus()
	case "version", "--version", "-v":
		fmt.Printf("microclaw %s\n", version)
	case "help", "--help", "-h":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`microclaw — lightweight AI agent gateway

Usage:
  microclaw <command> [flags]

Commands:
  gateway / start  Start the gateway server
  init / setup     Create default config at ~/.microclaw/config.yaml
  config           Show current config
  status           Check if gateway is running
  version          Print version
  help             Show this help

Flags:
  --config <path>   Config file (default: ~/.microclaw/config.yaml)
  --port <port>     Override port
  --bind <addr>     Override bind address
  --no-ui           Disable web UI

Environment:
  OPENAI_API_KEY    Default API key for OpenAI provider
  MICROCLAW_TOKEN   Gateway auth token`)
}

func cmdGateway() {
	cfgPath := resolveFlag("--config", "")
	port := resolveFlag("--port", "")
	bind := resolveFlag("--bind", "")
	noUI := hasFlag("--no-ui")

	cfg, err := config.Load(cfgPath)
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	if port != "" {
		cfg.Gateway.Port = port
	}
	if bind != "" {
		cfg.Gateway.Bind = bind
	}
	if noUI {
		cfg.Gateway.UI = false
	}
	if cfg.Gateway.Port == "" {
		cfg.Gateway.Port = "3000"
	}
	if cfg.Gateway.Bind == "" {
		cfg.Gateway.Bind = "127.0.0.1"
	}

	log.Printf("starting v%s on %s:%s", version, cfg.Gateway.Bind, cfg.Gateway.Port)
	log.Printf("agents: %d | channels: %d | cron: %d",
		len(cfg.Agents), len(cfg.Channels), len(cfg.Cron))

	srv := gateway.New(cfg)

	// Graceful shutdown
	done := make(chan os.Signal, 1)
	signal.Notify(done, syscall.SIGINT, syscall.SIGTERM)

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Start()
	}()

	select {
	case sig := <-done:
		log.Printf("received %s, shutting down...", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(ctx)
		log.Println("goodbye 🐾")
	case err := <-errCh:
		if err != nil && err != http.ErrServerClosed {
			log.Fatalf("gateway error: %v", err)
		}
	}
}

func cmdInit() {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}

	dir := home + "/.microclaw"
	if err := os.MkdirAll(dir, 0755); err != nil {
		log.Fatal(err)
	}

	cfgPath := dir + "/config.yaml"
	if _, err := os.Stat(cfgPath); err == nil {
		fmt.Printf("Config already exists at %s\n", cfgPath)
		fmt.Print("Overwrite? [y/N] ")
		var answer string
		fmt.Scanln(&answer)
		if strings.ToLower(answer) != "y" {
			fmt.Println("Aborted.")
			return
		}
	}

	defaultCfg := `# microclaw configuration
# Docs: https://github.com/microclaw/microclaw

gateway:
  port: "3000"
  bind: "127.0.0.1"
  # token: ""  # Set for auth (or use MICROCLAW_TOKEN env)
  ui: true

agents:
  - name: assistant
    model: gpt-4o-mini
    provider: openai
    apiKey: ${OPENAI_API_KEY}
    baseUrl: https://api.openai.com/v1
    system: |
      You are a helpful AI assistant running on microclaw.
      You have access to shell commands, file operations, and web tools.
      Be concise and helpful. Use tools when needed.
    temperature: 0.7
    maxTokens: 4096
    tools:
      - exec
      - read
      - write
      - web_search
      - web_fetch

  # Add more agents:
  # - name: coder
  #   model: claude-sonnet-4-20250514
  #   provider: openai  # works with any OpenAI-compatible API
  #   apiKey: ${ANTHROPIC_API_KEY}
  #   baseUrl: https://api.anthropic.com/v1
  #   system: "You are an expert programmer."

channels:
  - type: webchat
    name: default
    enabled: true

cron: []
  # - name: morning-brief
  #   schedule: "0 9 * * *"
  #   agent: assistant
  #   message: "Good morning! What should I focus on today?"
  #   enabled: true
`

	if err := os.WriteFile(cfgPath, []byte(defaultCfg), 0644); err != nil {
		log.Fatal(err)
	}

	fmt.Printf("✅ Config created at %s\n", cfgPath)
	fmt.Println("\nNext steps:")
	fmt.Println("  1. Set your API key:  export OPENAI_API_KEY=sk-...")
	fmt.Printf("  2. Edit config:       nano %s\n", cfgPath)
	fmt.Println("  3. Start gateway:     microclaw gateway")
}

func cmdConfig() {
	cfg, err := config.Load("")
	if err != nil {
		log.Fatalf("config error: %v", err)
	}
	fmt.Printf("📋 microclaw config\n\n")
	fmt.Printf("  Gateway:    %s:%s\n", cfg.Gateway.Bind, cfg.Gateway.Port)
	fmt.Printf("  UI:         %v\n", cfg.Gateway.UI)
	if cfg.Gateway.Token != "" {
		fmt.Printf("  Token:      %s\n", config.MaskSecret(cfg.Gateway.Token))
	}
	fmt.Printf("  Agents:     %d\n", len(cfg.Agents))
	for _, a := range cfg.Agents {
		keyHint := "not set"
		if a.APIKey != "" {
			keyHint = config.MaskSecret(a.APIKey)
		}
		fmt.Printf("    - %s (%s) key=%s\n", a.Name, a.Model, keyHint)
	}
	fmt.Printf("  Channels:   %d\n", len(cfg.Channels))
	for _, c := range cfg.Channels {
		fmt.Printf("    - %s (%s) enabled=%v\n", c.Name, c.Type, c.Enabled)
	}
	fmt.Printf("  Cron jobs:  %d\n", len(cfg.Cron))
}

func cmdStatus() {
	cfg, err := config.Load("")
	if err != nil {
		log.Fatalf("config error: %v", err)
	}
	if cfg.Gateway.Port == "" {
		cfg.Gateway.Port = "3000"
	}

	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%s/api/health", cfg.Gateway.Port))
	if err != nil {
		fmt.Printf("❌ Gateway is not running on port %s\n", cfg.Gateway.Port)
		os.Exit(1)
	}
	defer resp.Body.Close()

	if resp.StatusCode == 200 {
		fmt.Printf("✅ Gateway is running on port %s\n", cfg.Gateway.Port)
	} else {
		fmt.Printf("⚠️  Gateway returned status %d\n", resp.StatusCode)
	}
}

func resolveFlag(name, fallback string) string {
	for i, arg := range os.Args {
		if arg == name && i+1 < len(os.Args) {
			return os.Args[i+1]
		}
		if strings.HasPrefix(arg, name+"=") {
			return strings.TrimPrefix(arg, name+"=")
		}
	}
	return fallback
}

func hasFlag(name string) bool {
	for _, arg := range os.Args {
		if arg == name {
			return true
		}
	}
	return false
}
