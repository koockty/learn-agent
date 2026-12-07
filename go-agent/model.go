package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content,omitempty"`
	ToolCalls  []toolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

type toolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function functionCall `json:"function"`
}

type functionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type toolDefinition struct {
	Type     string             `json:"type"`
	Function functionDefinition `json:"function"`
}

type functionDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

type chatRequest struct {
	Model    string           `json:"model"`
	Messages []message        `json:"messages"`
	Tools    []toolDefinition `json:"tools,omitempty"`
}

type chatClient struct {
	http    *http.Client
	baseURL string
	apiKey  string
	model   string
}

func (c chatClient) complete(ctx context.Context, messages []message, tools []toolDefinition) (message, error) {
	body, err := json.Marshal(chatRequest{
		Model:    c.model,
		Messages: messages,
		Tools:    tools,
	})
	if err != nil {
		return message{}, fmt.Errorf("encode model request: %w", err)
	}
	endpoint := strings.TrimRight(c.baseURL, "/") + "/chat/completions"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return message{}, fmt.Errorf("build model request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		request.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	response, err := c.http.Do(request)
	if err != nil {
		return message{}, fmt.Errorf("call model: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		detail, _ := io.ReadAll(io.LimitReader(response.Body, 4<<10))
		return message{}, fmt.Errorf("model returned HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(detail)))
	}

	var result struct {
		Choices []struct {
			Message      message `json:"message"`
			FinishReason string  `json:"finish_reason"`
		} `json:"choices"`
	}
	const maxResponseSize = 4 << 20
	payload, err := io.ReadAll(io.LimitReader(response.Body, maxResponseSize+1))
	if err != nil {
		return message{}, fmt.Errorf("read model response: %w", err)
	}
	if len(payload) > maxResponseSize {
		return message{}, errors.New("model response exceeds 4 MiB")
	}
	if err := json.Unmarshal(payload, &result); err != nil {
		return message{}, fmt.Errorf("decode model response: %w", err)
	}
	if len(result.Choices) == 0 || result.Choices[0].Message.Role != "assistant" {
		return message{}, errors.New("model response has no assistant message")
	}
	choice := result.Choices[0]
	switch choice.FinishReason {
	case "length", "content_filter":
		return message{}, fmt.Errorf("model response stopped early: %s", choice.FinishReason)
	}
	return choice.Message, nil
}
