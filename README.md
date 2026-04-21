# 🐾 microclaw

A lightweight AI agent gateway — OpenClaw rewritten in Go.

**6.2MB single binary. Zero dependencies. Same core functionality.**

## What

microclaw is a reimplementation of [OpenClaw](https://github.com/openclaw/openclaw)'s gateway core in Go, producing a static binary that's **130x smaller** than the original TypeScript version.

| | OpenClaw | microclaw |
|---|---|---|
| **Language** | TypeScript | Go |
| **Source files** | 6,748 | 8 |
| **Lines of code** | ~200,000+ | ~1,800 |
| **Binary size** | GBs (Node + deps) | **6.2 MB** |
| **Runtime deps** | Node.js | None |

## Features

- 🚀 **Gateway server** — HTTP + WebSocket with graceful shutdown
- 🤖 **Multi-agent** — configure multiple agents with different models/providers
- 💬 **Webchat UI** — sidebar, session list, model switcher, dark/light theme
- 🔧 **Tool execution** — exec, read, write, web_search, web_fetch
- ⏰ **Cron scheduler** — scheduled agent tasks with full cron syntax
- 💾 **Session persistence** — conversation history saved to disk
- 📡 **Streaming** — SSE + WebSocket streaming for real-time output
- 🔄 **Config hot-reload** — reload config without restart
- 🔐 **Auth** — Bearer token auth on API endpoints
- 📝 **Env substitution** — `${VAR}` and `${VAR:-default}` in config
- 🎯 **Skills** — load skill files from `~/.microclaw/skills/`
- 📊 **Health monitoring** — `/api/health` with agent/session/client counts

## Quick Start

```bash
# Build
make build                    # → 6.2MB binary

# Initialize config
./microclaw init

# Set API key
export OPENAI_API_KEY=sk-...

# Start
./microclaw gateway

# Open http://127.0.0.1:3000
```

## Docker

```bash
docker compose up -d
```

## Configuration

`~/.microclaw/config.yaml`:

```yaml
gateway:
  port: "3000"
  bind: "127.0.0.1"
  token: ""              # Or set MICROCLAW_TOKEN env
  ui: true

agents:
  - name: assistant
    model: gpt-4o-mini
    provider: openai
    apiKey: ${OPENAI_API_KEY}
    baseUrl: https://api.openai.com/v1
    system: "You are a helpful AI assistant."
    temperature: 0.7
    maxTokens: 4096
    tools: [exec, read, write, web_search, web_fetch]

  - name: coder
    model: claude-sonnet-4-20250514
    provider: openai
    apiKey: ${ANTHROPIC_API_KEY}
    baseUrl: https://api.anthropic.com/v1
    system: "You are an expert programmer."

channels:
  - type: webchat
    name: default
    enabled: true

cron:
  - name: morning-brief
    schedule: "0 9 * * *"
    agent: assistant
    message: "Good morning! Summarize today's priorities."
    enabled: true
```

## API

| Endpoint | Method | Description |
|---|---|---|
| `/` | GET | Webchat UI |
| `/ws` | WebSocket | Real-time chat |
| `/api/chat` | POST | Send message |
| `/api/sessions` | GET | List sessions |
| `/api/agents` | GET | List agents |
| `/api/health` | GET | Health check |
| `/api/cron` | GET/POST/DELETE | Manage cron jobs |
| `/api/config/reload` | POST | Hot-reload config |
| `/api/reset` | POST | Reset session |
| `/api/agent/switch` | POST | Switch active agent |

### Examples

```bash
# Chat
curl -X POST http://localhost:3000/api/chat \
  -H 'Content-Type: application/json' \
  -d '{"message": "Hello!", "agent": "assistant"}'

# Stream
curl -N -X POST http://localhost:3000/api/chat \
  -H 'Content-Type: application/json' \
  -d '{"message": "Tell me a story", "stream": true}'

# Health
curl http://localhost:3000/api/health

# Hot-reload config
curl -X POST http://localhost:3000/api/config/reload
```

## Built-in Tools

| Tool | Description |
|---|---|
| `exec` | Run shell commands |
| `read` | Read file contents |
| `write` | Write files |
| `web_search` | Web search (needs `ddgr`) |
| `web_fetch` | Fetch URL content |

## Architecture

```
cmd/main.go              CLI entry + signal handling
internal/
  config/                YAML config + env substitution + hot-reload
  gateway/               HTTP/WS server, auth, routing, Control UI
  agent/                 LLM chat loop with tool execution
  session/               Conversation persistence
  channel/               WebChat WebSocket handler
  tool/                  Tool registry + built-in tools
  cron/                  Job scheduler
  llm/                   OpenAI-compatible streaming client
  skill/                 Skill discovery and loading
```

## License

MIT
