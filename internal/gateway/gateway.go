package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/microclaw/internal/agent"
	"github.com/microclaw/internal/channel"
	configPkg "github.com/microclaw/internal/config"
	mcron "github.com/microclaw/internal/cron"
	"github.com/microclaw/internal/middleware"
	"github.com/microclaw/internal/session"
	"github.com/microclaw/internal/tool"
)

type Server struct {
	config   *configPkg.Config
	sessions *session.Manager
	tools    *tool.Registry
	agents   map[string]*agent.Runtime
	webchat  *channel.WebChat
	cron     *mcron.Scheduler
	server   *http.Server
	upgrader websocket.Upgrader
	mu       sync.RWMutex
}

func New(cfg *configPkg.Config) *Server {
	s := &Server{
		config:   cfg,
		tools:    tool.NewRegistry(),
		agents:   make(map[string]*agent.Runtime),
		upgrader: websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }},
	}

	sm, err := session.NewManager("")
	if err != nil {
		log.Printf("warning: session manager init failed: %v", err)
		sm = &session.Manager{}
	}
	s.sessions = sm

	for _, a := range cfg.Agents {
		s.agents[a.Name] = agent.NewRuntime(a, s.sessions, s.tools)
	}
	if len(s.agents) == 0 {
		defaultAgent := configPkg.Agent{
			Name:     "default",
			Model:    "gpt-4o-mini",
			Provider: "openai",
		}
		s.agents["default"] = agent.NewRuntime(defaultAgent, s.sessions, s.tools)
	}

	s.webchat = channel.NewWebChat(s.defaultHandler)
	s.cron = mcron.NewScheduler(s.cronHandler)
	s.cron.LoadJobs(cfg.Cron)

	return s
}

// buildHandler creates the HTTP handler chain with middleware
func (s *Server) buildHandler() http.Handler {
	mux := http.NewServeMux()

	// WebSocket
	mux.HandleFunc("/ws", s.handleWS)

	// REST API
	mux.HandleFunc("/api/chat", s.handleChat)
	mux.HandleFunc("/api/sessions", s.handleSessions)
	mux.HandleFunc("/api/agents", s.handleAgents)
	mux.HandleFunc("/api/health", s.handleHealth)
	mux.HandleFunc("/api/cron", s.handleCron)
	mux.HandleFunc("/api/config/reload", s.handleConfigReload)
	mux.HandleFunc("/api/reset", s.handleReset)
	mux.HandleFunc("/api/agent/switch", s.handleAgentSwitch)

	// Control UI
	mux.HandleFunc("/", s.handleUI)

	// Auth middleware
	var handler http.Handler = mux
	handler = s.authMiddleware(handler)
	handler = middleware.RequestLogger(handler)
	handler = middleware.CORS(handler)
	handler = middleware.Recovery(handler)

	return handler
}

func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.config.Gateway.Token == "" {
			next.ServeHTTP(w, r)
			return
		}

		// Skip auth for these paths
		skip := map[string]bool{
			"/api/health": true,
			"/":           true,
		}
		if skip[r.URL.Path] {
			next.ServeHTTP(w, r)
			return
		}

		token := ""
		auth := r.Header.Get("Authorization")
		if len(auth) > 7 && auth[:7] == "Bearer " {
			token = auth[7:]
		}
		if token == "" {
			token = r.URL.Query().Get("token")
		}
		if token != s.config.Gateway.Token {
			http.Error(w, `{"error":"unauthorized"}`, 401)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) Start() error {
	addr := fmt.Sprintf("%s:%s", s.config.Gateway.Bind, s.config.Gateway.Port)
	log.Printf("Gateway listening on %s", addr)

	s.cron.Start()

	server := &http.Server{
		Addr:         addr,
		Handler:      s.buildHandler(),
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}
	s.server = server

	return server.ListenAndServe()
}

func (s *Server) Shutdown(ctx context.Context) {
	log.Println("shutting down gateway...")
	s.cron.Stop()
	if s.server != nil {
		s.server.Shutdown(ctx)
	}
}

func (s *Server) defaultHandler(sessionKey, message string) (string, error) {
	return s.routeToAgent("default", sessionKey, message)
}

func (s *Server) cronHandler(agentName, sessionKey, message string) (string, error) {
	return s.routeToAgent(agentName, sessionKey, message)
}

func (s *Server) routeToAgent(agentName, sessionKey, message string) (string, error) {
	s.mu.RLock()
	rt, ok := s.agents[agentName]
	s.mu.RUnlock()

	if !ok {
		rt = s.agents["default"]
	}
	if rt == nil {
		return "", fmt.Errorf("no agent available")
	}

	return rt.Chat(sessionKey, message)
}

// WebSocket handler
func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("ws upgrade error: %v", err)
		return
	}
	s.webchat.HandleWS(conn)
}

// POST /api/chat
func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, 405)
		return
	}

	var req struct {
		Session string `json:"session"`
		Agent   string `json:"agent"`
		Message string `json:"message"`
		Stream  bool   `json:"stream"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid json"}`, 400)
		return
	}

	if req.Session == "" {
		req.Session = "default"
	}
	if req.Agent == "" {
		req.Agent = "default"
	}
	if req.Message == "" {
		http.Error(w, `{"error":"message is required"}`, 400)
		return
	}

	s.mu.RLock()
	rt, ok := s.agents[req.Agent]
	s.mu.RUnlock()
	if !ok {
		rt = s.agents["default"]
	}
	if rt == nil {
		http.Error(w, `{"error":"no agent available"}`, 500)
		return
	}

	if req.Stream {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, `{"error":"streaming not supported"}`, 500)
			return
		}

		err := rt.ChatStream(req.Session, req.Message, func(token string) {
			fmt.Fprintf(w, "data: %s\n\n", token)
			flusher.Flush()
		})
		if err != nil {
			fmt.Fprintf(w, "event: error\ndata: %s\n\n", err.Error())
		}
		fmt.Fprintf(w, "data: [DONE]\n\n")
		return
	}

	response, err := rt.Chat(req.Session, req.Message)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), 500)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"response": response,
		"session":  req.Session,
		"agent":    req.Agent,
	})
}

// GET /api/sessions
func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	sessions := s.sessions.List()
	type sessionInfo struct {
		Key       string `json:"key"`
		Agent     string `json:"agent"`
		Messages  int    `json:"messages"`
		UpdatedAt string `json:"updatedAt"`
	}

	infos := make([]sessionInfo, len(sessions))
	for i, sess := range sessions {
		infos[i] = sessionInfo{
			Key:       sess.Key,
			Agent:     sess.Agent,
			Messages:  len(sess.Messages),
			UpdatedAt: sess.UpdatedAt.Format(time.RFC3339),
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(infos)
}

// GET /api/agents
func (s *Server) handleAgents(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	type agentInfo struct {
		Name    string `json:"name"`
		Model   string `json:"model"`
		Tools   int    `json:"tools"`
	}

	infos := make([]agentInfo, 0, len(s.config.Agents))
	for _, a := range s.config.Agents {
		infos = append(infos, agentInfo{
			Name:  a.Name,
			Model: a.Model,
			Tools: len(a.Tools),
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(infos)
}

// GET /api/health
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":   "ok",
		"version":  "0.1.0",
		"agents":   len(s.agents),
		"sessions": len(s.sessions.List()),
		"clients":  s.webchat.ClientCount(),
	})
}

// /api/cron
func (s *Server) handleCron(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch r.Method {
	case http.MethodGet:
		json.NewEncoder(w).Encode(s.cron.ListJobs())
	case http.MethodPost:
		var job configPkg.CronJob
		if err := json.NewDecoder(r.Body).Decode(&job); err != nil {
			http.Error(w, `{"error":"invalid json"}`, 400)
			return
		}
		job.Enabled = true
		if err := s.cron.AddJob(job); err != nil {
			http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), 400)
			return
		}
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(map[string]string{"status": "created"})
	case http.MethodDelete:
		var req struct {
			Name string `json:"name"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		s.cron.RemoveJob(req.Name)
		json.NewEncoder(w).Encode(map[string]string{"status": "removed"})
	default:
		http.Error(w, `{"error":"method not allowed"}`, 405)
	}
}

// / - Control UI
func (s *Server) handleUI(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html")
	fmt.Fprint(w, controlUIHTML)
}
