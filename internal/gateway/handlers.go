package gateway

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/microclaw/internal/agent"
	configPkg "github.com/microclaw/internal/config"
	mcron "github.com/microclaw/internal/cron"
)

// POST /api/config/reload — hot-reload config without restart
func (s *Server) handleConfigReload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}

	log.Println("[config] hot-reload requested")

	newCfg, err := configPkg.Load("")
	if err != nil {
		http.Error(w, "config reload failed: "+err.Error(), 500)
		return
	}

	s.mu.Lock()
	oldAgentCount := len(s.agents)

	s.agents = make(map[string]*agent.Runtime)
	for _, a := range newCfg.Agents {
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
	s.config = newCfg
	s.mu.Unlock()

	s.cron.Stop()
	s.cron = mcron.NewScheduler(s.cronHandler)
	s.cron.LoadJobs(newCfg.Cron)
	s.cron.Start()

	log.Printf("[config] reloaded: %d -> %d agents", oldAgentCount, len(newCfg.Agents))

	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":   "reloaded",
		"agents":   len(newCfg.Agents),
		"channels": len(newCfg.Channels),
		"cronJobs": len(newCfg.Cron),
	})
}

// POST /api/reset — reset a session
func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}

	var req struct {
		Session string `json:"session"`
	}
	json.NewDecoder(r.Body).Decode(&req)
	if req.Session == "" {
		req.Session = "default"
	}

	s.sessions.Reset(req.Session)
	log.Printf("[session] reset: %s", req.Session)

	json.NewEncoder(w).Encode(map[string]string{
		"status":  "reset",
		"session": req.Session,
	})
}

// POST /api/agent/switch — switch active agent for a session
func (s *Server) handleAgentSwitch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}

	var req struct {
		Session string `json:"session"`
		Agent   string `json:"agent"`
	}
	json.NewDecoder(r.Body).Decode(&req)

	s.mu.RLock()
	_, exists := s.agents[req.Agent]
	s.mu.RUnlock()

	if !exists {
		http.Error(w, "agent not found: "+req.Agent, 404)
		return
	}

	sess := s.sessions.GetOrCreate(req.Session, req.Agent)
	_ = sess

	json.NewEncoder(w).Encode(map[string]string{
		"status":  "switched",
		"session": req.Session,
		"agent":   req.Agent,
	})
}
