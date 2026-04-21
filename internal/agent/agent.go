package agent

import (
	"encoding/json"
	"fmt"
	"log"

	"github.com/microclaw/internal/config"
	"github.com/microclaw/internal/llm"
	"github.com/microclaw/internal/session"
	"github.com/microclaw/internal/tool"
)

type Runtime struct {
	agent   config.Agent
	llm     *llm.Client
	sessions *session.Manager
	tools   *tool.Registry
}

func NewRuntime(agent config.Agent, sessions *session.Manager, tools *tool.Registry) *Runtime {
	return &Runtime{
		agent:   agent,
		llm:     llm.NewClient(agent),
		sessions: sessions,
		tools:   tools,
	}
}

func (r *Runtime) Name() string {
	return r.agent.Name
}

// Chat processes a user message and returns the assistant response
func (r *Runtime) Chat(sessionKey, userMessage string) (string, error) {
	s := r.sessions.GetOrCreate(sessionKey, r.agent.Name)

	// Add system prompt if first message
	messages := []llm.Message{}
	if r.agent.System != "" && len(s.Messages) == 0 {
		messages = append(messages, llm.Message{Role: "system", Content: r.agent.System})
	}

	// Add history
	messages = append(messages, s.Messages...)

	// Add user message
	userMsg := llm.Message{Role: "user", Content: userMessage}
	messages = append(messages, userMsg)
	r.sessions.AppendMessage(sessionKey, userMsg)

	// Get tool definitions
	toolDefs := r.buildToolDefs()

	// Agent loop: keep calling LLM until no more tool calls (max 10 iterations)
	for i := 0; i < 10; i++ {
		resp, err := r.llm.Chat(messages, toolDefs)
		if err != nil {
			return "", fmt.Errorf("LLM error: %w", err)
		}

		if len(resp.Choices) == 0 {
			return "", fmt.Errorf("no response from LLM")
		}

		choice := resp.Choices[0]

		// Check for tool calls
		if choice.FinishReason == "tool_calls" || hasToolCalls(choice.Message) {
			// Add assistant message with tool calls
			messages = append(messages, choice.Message)

			// Execute each tool call
			toolResults := r.executeToolCalls(choice.Message)
			messages = append(messages, toolResults...)
			continue
		}

		// Final text response
		assistantMsg := llm.Message{Role: "assistant", Content: choice.Message.Content}
		r.sessions.AppendMessage(sessionKey, assistantMsg)
		return choice.Message.Content, nil
	}

	return "", fmt.Errorf("max iterations reached")
}

// ChatStream processes a message with streaming response
func (r *Runtime) ChatStream(sessionKey, userMessage string, onToken func(string)) error {
	s := r.sessions.GetOrCreate(sessionKey, r.agent.Name)

	messages := []llm.Message{}
	if r.agent.System != "" && len(s.Messages) == 0 {
		messages = append(messages, llm.Message{Role: "system", Content: r.agent.System})
	}
	messages = append(messages, s.Messages...)
	userMsg := llm.Message{Role: "user", Content: userMessage}
	messages = append(messages, userMsg)
	r.sessions.AppendMessage(sessionKey, userMsg)

	toolDefs := r.buildToolDefs()

	for i := 0; i < 10; i++ {
		var fullContent string
		var toolCallsDetected bool

		err := r.llm.ChatStream(messages, toolDefs, func(chunk llm.StreamChunk) error {
			for _, c := range chunk.Choices {
				if c.Delta != nil {
					if c.Delta.Content != "" {
						fullContent += c.Delta.Content
						onToken(c.Delta.Content)
					}
					// Check for tool call delta (simplified)
					if c.FinishReason == "tool_calls" {
						toolCallsDetected = true
					}
				}
			}
			return nil
		})
		if err != nil {
			return err
		}

		if !toolCallsDetected {
			assistantMsg := llm.Message{Role: "assistant", Content: fullContent}
			r.sessions.AppendMessage(sessionKey, assistantMsg)
			return nil
		}

		// For tool calls, fall back to non-streaming
		// (streaming tool calls is complex, simplified approach)
		resp, err := r.llm.Chat(messages, toolDefs)
		if err != nil {
			return err
		}
		if len(resp.Choices) > 0 {
			messages = append(messages, resp.Choices[0].Message)
			toolResults := r.executeToolCalls(resp.Choices[0].Message)
			messages = append(messages, toolResults...)
		}
	}

	return fmt.Errorf("max iterations reached")
}

func (r *Runtime) buildToolDefs() []llm.ToolDef {
	llmDefs := r.tools.LLMDefinitions()
	data, _ := json.Marshal(llmDefs)
	var defs []llm.ToolDef
	json.Unmarshal(data, &defs)
	return defs
}

func (r *Runtime) executeToolCalls(msg llm.Message) []llm.Message {
	// Parse tool calls from the message
	// This is simplified - real implementation depends on the LLM response format
	var results []llm.Message

	// Try to parse tool_calls from JSON
	type ToolCall struct {
		ID       string `json:"id"`
		Type     string `json:"type"`
		Function struct {
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"function"`
	}

	// We need to extract tool calls from the message
	// In a real implementation, this would be parsed from the response
	// For now, we handle it via JSON unmarshaling
	rawJSON, err := json.Marshal(msg)
	if err != nil {
		return results
	}

	var parsed struct {
		ToolCalls []ToolCall `json:"tool_calls"`
	}
	if err := json.Unmarshal(rawJSON, &parsed); err != nil {
		return results
	}

	for _, tc := range parsed.ToolCalls {
		var args map[string]interface{}
		json.Unmarshal([]byte(tc.Function.Arguments), &args)

		log.Printf("[tool] executing %s(%v)", tc.Function.Name, args)

		result, err := r.tools.Execute(tc.Function.Name, args)
		output := ""
		if err != nil {
			output = fmt.Sprintf("Error: %s", err.Error())
		} else if result.Error != "" {
			output = fmt.Sprintf("Error: %s\nOutput: %s", result.Error, result.Output)
		} else {
			output = result.Output
		}

		results = append(results, llm.Message{
			Role:      "tool",
			Content:   output,
		})
	}

	return results
}

func hasToolCalls(msg llm.Message) bool {
	// Check if the message contains tool calls
	raw, err := json.Marshal(msg)
	if err != nil {
		return false
	}
	var check struct {
		ToolCalls []interface{} `json:"tool_calls"`
	}
	json.Unmarshal(raw, &check)
	return len(check.ToolCalls) > 0
}
