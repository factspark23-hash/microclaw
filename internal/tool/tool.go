package tool

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Result struct {
	Output string `json:"output"`
	Error  string `json:"error,omitempty"`
}

type Handler func(args map[string]interface{}) (*Result, error)

type ToolDef struct {
	Name        string
	Description string
	Parameters  map[string]interface{}
}

type Registry struct {
	handlers map[string]Handler
	defs     map[string]ToolDef
}

func NewRegistry() *Registry {
	r := &Registry{
		handlers: make(map[string]Handler),
		defs:     make(map[string]ToolDef),
	}
	r.registerBuiltinTools()
	return r
}

func (r *Registry) Register(name, description string, params map[string]interface{}, handler Handler) {
	r.handlers[name] = handler
	r.defs[name] = ToolDef{
		Name:        name,
		Description: description,
		Parameters:  params,
	}
}

func (r *Registry) Execute(name string, args map[string]interface{}) (*Result, error) {
	h, ok := r.handlers[name]
	if !ok {
		return nil, fmt.Errorf("unknown tool: %s", name)
	}
	return h(args)
}

func (r *Registry) LLMDefinitions() []map[string]interface{} {
	var defs []map[string]interface{}
	for _, d := range r.defs {
		defs = append(defs, map[string]interface{}{
			"type": "function",
			"function": map[string]interface{}{
				"name":        d.Name,
				"description": d.Description,
				"parameters":  d.Parameters,
			},
		})
	}
	return defs
}

func (r *Registry) HasTool(name string) bool {
	_, ok := r.handlers[name]
	return ok
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "\n... (truncated)"
}

func (r *Registry) registerBuiltinTools() {
	r.Register("exec", "Execute a shell command and return output", map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"command": map[string]interface{}{
				"type":        "string",
				"description": "Shell command to execute",
			},
		},
		"required": []string{"command"},
	}, func(args map[string]interface{}) (*Result, error) {
		cmdStr, ok := args["command"].(string)
		if !ok {
			return nil, fmt.Errorf("missing 'command' argument")
		}
		cmd := exec.Command("sh", "-c", cmdStr)
		out, err := cmd.CombinedOutput()
		result := &Result{Output: truncate(string(out), 10000)}
		if err != nil {
			result.Error = err.Error()
		}
		return result, nil
	})

	r.Register("read", "Read the contents of a file", map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"path": map[string]interface{}{
				"type":        "string",
				"description": "File path to read",
			},
		},
		"required": []string{"path"},
	}, func(args map[string]interface{}) (*Result, error) {
		path, _ := args["path"].(string)
		data, err := os.ReadFile(path)
		if err != nil {
			return &Result{Error: err.Error()}, nil
		}
		return &Result{Output: truncate(string(data), 10000)}, nil
	})

	r.Register("write", "Write content to a file", map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"path": map[string]interface{}{
				"type":        "string",
				"description": "File path to write",
			},
			"content": map[string]interface{}{
				"type":        "string",
				"description": "Content to write",
			},
		},
		"required": []string{"path", "content"},
	}, func(args map[string]interface{}) (*Result, error) {
		path, _ := args["path"].(string)
		content, _ := args["content"].(string)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return &Result{Error: err.Error()}, nil
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			return &Result{Error: err.Error()}, nil
		}
		return &Result{Output: fmt.Sprintf("Wrote %d bytes to %s", len(content), path)}, nil
	})

	r.Register("web_search", "Search the web for information", map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"query": map[string]interface{}{
				"type":        "string",
				"description": "Search query",
			},
		},
		"required": []string{"query"},
	}, func(args map[string]interface{}) (*Result, error) {
		query, _ := args["query"].(string)
		cmd := exec.Command("ddgr", "--np", "-n", "3", "--json", query)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return &Result{Output: fmt.Sprintf("Search for: %s\n(install 'ddgr' for web search)", query)}, nil
		}
		return &Result{Output: string(out)}, nil
	})

	r.Register("web_fetch", "Fetch content from a URL", map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"url": map[string]interface{}{
				"type":        "string",
				"description": "URL to fetch",
			},
		},
		"required": []string{"url"},
	}, func(args map[string]interface{}) (*Result, error) {
		url, _ := args["url"].(string)
		if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
			return &Result{Error: "only http/https URLs allowed"}, nil
		}
		cmd := exec.Command("curl", "-sL", "--max-time", "10", url)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return &Result{Error: err.Error()}, nil
		}
		return &Result{Output: truncate(string(out), 10000)}, nil
	})
}

// Make json import used
var _ = json.Marshal
