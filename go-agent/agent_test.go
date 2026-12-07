package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func TestAgentReadsEditsAndReturnsToolResults(t *testing.T) {
	workspace := t.TempDir()
	path := filepath.Join(workspace, "task.txt")
	if err := os.WriteFile(path, []byte("状态：待办\n"), 0644); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	tools, err := newToolRegistry(fileTools(root)...)
	if err != nil {
		t.Fatal(err)
	}

	verifyResult := func(history []message, callID, key, want string) {
		t.Helper()
		call, result := history[len(history)-2], history[len(history)-1]
		if call.Role != "assistant" || len(call.ToolCalls) != 1 || call.ToolCalls[0].ID != callID ||
			result.Role != "tool" || result.ToolCallID != callID {
			t.Fatalf("unexpected tool history: %+v, %+v", call, result)
		}
		var observation map[string]string
		if err := json.Unmarshal([]byte(result.Content), &observation); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(observation[key], want) {
			t.Fatalf("tool observation = %v, want %s containing %q", observation, key, want)
		}
	}
	responses := []string{
		`{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","content":null,"tool_calls":[{"id":"read","type":"function","function":{"name":"read_file","arguments":"{\"path\":\"task.txt\"}"}}]}}]}`,
		`{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[{"id":"wrong","type":"function","function":{"name":"edit_file","arguments":"{\"path\":\"task.txt\",\"old_text\":\"不存在\",\"new_text\":\"完成\"}"}}]}}]}`,
		`{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[{"id":"edit","type":"function","function":{"name":"edit_file","arguments":"{\"path\":\"task.txt\",\"old_text\":\"待办\",\"new_text\":\"完成\"}"}}]}}]}`,
		`{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"已改为完成。"}}]}`,
	}
	requests := 0
	client := chatClient{
		baseURL: "https://model.example/v1/",
		apiKey:  "test-key",
		model:   "test-model",
		http: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			defer request.Body.Close()
			if request.Method != http.MethodPost || request.URL.Path != "/v1/chat/completions" ||
				request.Header.Get("Authorization") != "Bearer test-key" {
				t.Fatalf("unexpected model request: %s %s", request.Method, request.URL)
			}
			var sent chatRequest
			if err := json.NewDecoder(request.Body).Decode(&sent); err != nil {
				t.Fatal(err)
			}
			if sent.Model != "test-model" || len(sent.Tools) != 2 || len(sent.Messages) != 2+2*requests {
				t.Fatalf("unexpected request body at step %d: %+v", requests+1, sent)
			}
			switch requests {
			case 0:
				if sent.Messages[1].Role != "user" || sent.Messages[1].Content != "更新状态" {
					t.Fatalf("missing user task: %+v", sent.Messages)
				}
			case 1:
				verifyResult(sent.Messages, "read", "result", "状态：待办\n")
			case 2:
				verifyResult(sent.Messages, "wrong", "error", "old_text was not found")
			case 3:
				verifyResult(sent.Messages, "edit", "result", "task.txt")
			}
			if requests >= len(responses) {
				t.Fatal("unexpected additional model request")
			}
			response := responses[requests]
			requests++
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(response))}, nil
		})},
	}
	var trace bytes.Buffer
	answer, err := runAgent(context.Background(), client, tools, "更新状态", 6, &trace)
	if err != nil {
		t.Fatal(err)
	}
	if answer != "已改为完成。" || requests != 4 {
		t.Fatalf("got answer %q after %d model requests", answer, requests)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "状态：完成\n" {
		t.Fatalf("file content = %q", got)
	}
}

func TestAgentCallsRegisteredToolAndReportsUnknownTool(t *testing.T) {
	const schema = `{"type":"object","properties":{"text":{"type":"string"}},"required":["text"]}`
	definition := functionDefinition{Name: "uppercase", Description: "Convert text to uppercase.", Parameters: json.RawMessage(schema)}
	tools, err := newToolRegistry(tool{
		definition: definition,
		execute: func(_ context.Context, arguments json.RawMessage) (string, error) {
			var params struct {
				Text string `json:"text"`
			}
			if err := json.Unmarshal(arguments, &params); err != nil {
				return "", err
			}
			return strings.ToUpper(params.Text), nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	requests := 0
	client := chatClient{
		baseURL: "https://model.example/v1",
		model:   "test-model",
		http: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			defer request.Body.Close()
			var sent chatRequest
			if err := json.NewDecoder(request.Body).Decode(&sent); err != nil {
				t.Fatal(err)
			}
			if len(sent.Tools) != 1 || sent.Tools[0].Type != "function" ||
				sent.Tools[0].Function.Name != definition.Name || sent.Tools[0].Function.Description != definition.Description ||
				string(sent.Tools[0].Function.Parameters) != schema {
				t.Fatalf("unexpected tools: %+v", sent.Tools)
			}
			requests++
			var response string
			switch requests {
			case 1:
				response = `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[
					{"id":"missing","type":"function","function":{"name":"unknown","arguments":"{}"}},
					{"id":"uppercase","type":"function","function":{"name":"uppercase","arguments":"{\"text\":\"hello\"}"}}
				]}}]}`
			case 2:
				want := []message{
					{Role: "tool", ToolCallID: "missing", Content: `{"error":"unknown tool \"unknown\""}`},
					{Role: "tool", ToolCallID: "uppercase", Content: `{"result":"HELLO"}`},
				}
				if len(sent.Messages) != 5 || sent.Messages[2].Role != "assistant" || len(sent.Messages[2].ToolCalls) != len(want) {
					t.Fatalf("unexpected tool call history: %+v", sent.Messages)
				}
				for i, expected := range want {
					actual := sent.Messages[3+i]
					if actual.Role != expected.Role || actual.ToolCallID != expected.ToolCallID || actual.Content != expected.Content {
						t.Fatalf("tool message = %+v, want %+v", actual, expected)
					}
				}
				response = `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"HELLO"}}]}`
			default:
				t.Fatal("unexpected additional model request")
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(response))}, nil
		})},
	}
	answer, err := runAgent(context.Background(), client, tools, "Convert hello to uppercase", 2, io.Discard)
	if err != nil || answer != "HELLO" || requests != 2 {
		t.Fatalf("got answer %q and error %v after %d model requests", answer, err, requests)
	}
}

func TestFileToolsRespectWorkspaceAndExactMatches(t *testing.T) {
	parent := t.TempDir()
	workspace := filepath.Join(parent, "workspace")
	if err := os.Mkdir(workspace, 0755); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := os.Symlink("..", filepath.Join(workspace, "outside")); err != nil {
		t.Fatal(err)
	}
	edit := func(path, oldText, newText string) error {
		arguments, err := json.Marshal(map[string]string{"path": path, "old_text": oldText, "new_text": newText})
		if err != nil {
			t.Fatal(err)
		}
		_, err = runEditFile(root, arguments)
		return err
	}
	for _, path := range []string{"../escaped.txt", "outside/escaped.txt"} {
		if err := edit(path, "", "outside"); err == nil {
			t.Fatalf("edit outside workspace succeeded for %q", path)
		}
	}
	if err := edit("new.txt", "", "aaa"); err != nil {
		t.Fatal(err)
	}
	if err := edit("new.txt", "aa", "b"); err == nil {
		t.Fatal("edit with overlapping matches succeeded")
	}
	content, _, err := readTextFile(root, "new.txt")
	if err != nil || content != "aaa" {
		t.Fatalf("file content = %q, error = %v", content, err)
	}
}
