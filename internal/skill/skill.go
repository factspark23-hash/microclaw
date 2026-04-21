package skill

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// Skill represents a loaded skill with instructions
type Skill struct {
	Name        string
	Description string
	Content     string
	Path        string
}

// Manager handles skill discovery and loading
type Manager struct {
	skills   map[string]*Skill
	skillDir string
}

func NewManager(skillDir string) *Manager {
	if skillDir == "" {
		home, _ := os.UserHomeDir()
		skillDir = filepath.Join(home, ".microclaw", "skills")
	}
	m := &Manager{
		skills:   make(map[string]*Skill),
		skillDir: skillDir,
	}
	m.discover()
	return m
}

func (m *Manager) discover() {
	os.MkdirAll(m.skillDir, 0755)

	entries, err := os.ReadDir(m.skillDir)
	if err != nil {
		return
	}

	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		skillPath := filepath.Join(m.skillDir, e.Name(), "SKILL.md")
		data, err := os.ReadFile(skillPath)
		if err != nil {
			continue
		}

		skill := &Skill{
			Name:    e.Name(),
			Content: string(data),
			Path:    skillPath,
		}
		// Extract description from first line
		lines := strings.Split(string(data), "\n")
		if len(lines) > 0 {
			skill.Description = strings.TrimPrefix(lines[0], "# ")
		}

		m.skills[skill.Name] = skill
		log.Printf("[skill] loaded: %s", skill.Name)
	}
}

func (m *Manager) Get(name string) (*Skill, bool) {
	s, ok := m.skills[name]
	return s, ok
}

func (m *Manager) List() []*Skill {
	result := make([]*Skill, 0, len(m.skills))
	for _, s := range m.skills {
		result = append(result, s)
	}
	return result
}

// SystemPrompt returns skill instructions to inject into system prompt
func (m *Manager) SystemPrompt() string {
	if len(m.skills) == 0 {
		return ""
	}

	var b strings.Builder
	b.WriteString("\n## Available Skills\n\n")
	for _, s := range m.skills {
		b.WriteString(fmt.Sprintf("### %s\n%s\n\n", s.Name, truncate(s.Content, 500)))
	}
	return b.String()
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
