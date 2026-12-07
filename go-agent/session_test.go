package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func sessionCLIArgs(t *testing.T) (workspace, sessionPath string, args []string) {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("OPENAI_BASE_URL", "https://model.example/v1")
	t.Setenv("OPENAI_MODEL", "test-model")
	t.Setenv("OPENAI_API_KEY", "")
	workspace, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sessionPath = filepath.Join(t.TempDir(), "session.json")
	return workspace, sessionPath, []string{"-workspace", workspace, "-session", sessionPath}
}

func scriptedModel(t *testing.T, respond func(chatRequest) message) *http.Client {
	t.Helper()
	return &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		defer request.Body.Close()
		var sent chatRequest
		if err := json.NewDecoder(request.Body).Decode(&sent); err != nil {
			t.Fatal(err)
		}
		reply := respond(sent)
		payload, err := json.Marshal(map[string][]map[string]message{"choices": {{"message": reply}}})
		if err != nil {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(payload))}, nil
	})}
}

func TestCLIConversationPersistsHistory(t *testing.T) {
	workspace, sessionPath, args := sessionCLIArgs(t)
	want := []message{
		{Role: "user", Content: "记住松树"}, {Role: "assistant", Content: "记住了"},
		{Role: "user", Content: "刚才说了什么？"}, {Role: "assistant", Content: "松树"},
		{Role: "user", Content: "再说一遍"}, {Role: "assistant", Content: "还是松树"},
	}
	requests := 0
	client := scriptedModel(t, func(sent chatRequest) message {
		requests++
		if requests > 3 || len(sent.Messages) == 0 || sent.Messages[0].Role != "system" ||
			!reflect.DeepEqual(sent.Messages[1:], want[:2*requests-1]) {
			t.Fatalf("request %d has unexpected messages: %+v", requests, sent.Messages)
		}
		if requests == 1 {
			_, lock, err := openSession(sessionPath, workspace)
			if err == nil {
				lock.Close()
				t.Fatal("a second open acquired the active session lock")
			}
		}
		return want[2*requests-1]
	})
	var output bytes.Buffer
	if err := run(context.Background(), args, strings.NewReader("记住松树\n刚才说了什么？\n"), &output, io.Discard, client); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), append(args, "再说一遍"), strings.NewReader(""), &output, io.Discard, client); err != nil {
		t.Fatal(err)
	}
	if requests != 3 || output.String() != "记住了\n松树\n还是松树\n" {
		t.Fatalf("got %d requests and output %q", requests, output.String())
	}
	s, err := loadSession(sessionPath, workspace)
	if err != nil {
		t.Fatal(err)
	}
	if s.Active || s.Pending != nil || !reflect.DeepEqual(s.History[1:], want) {
		t.Fatalf("unexpected saved conversation: %+v", s)
	}
}

func TestCLIResumesInterruptedModelRequest(t *testing.T) {
	workspace, sessionPath, args := sessionCLIArgs(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	interrupted := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		request.Body.Close()
		cancel()
		return nil, request.Context().Err()
	})}
	if err := run(ctx, append(args, "先前的问题"), strings.NewReader(""), io.Discard, io.Discard, interrupted); err == nil || !strings.Contains(err.Error(), "-resume") {
		t.Fatalf("interrupted command returned %v", err)
	}
	s, err := loadSession(sessionPath, workspace)
	if err != nil {
		t.Fatal(err)
	}
	if !s.Active || s.Pending != nil || len(s.History) != 2 {
		t.Fatalf("unexpected interrupted conversation: %+v", s)
	}
	var output bytes.Buffer
	client := scriptedModel(t, func(sent chatRequest) message {
		if !reflect.DeepEqual(sent.Messages, s.History) {
			t.Fatalf("model received %+v, want %+v", sent.Messages, s.History)
		}
		return message{Role: "assistant", Content: "续跑成功"}
	})
	if err := run(context.Background(), append(args, "新的问题"), strings.NewReader(""), &output, io.Discard, client); err == nil || !strings.Contains(err.Error(), "unfinished turn") {
		t.Fatalf("new input returned %v", err)
	}
	if err := run(context.Background(), append(args, "-resume"), strings.NewReader(""), &output, io.Discard, client); err != nil || output.String() != "续跑成功\n" {
		t.Fatalf("resume returned %v, output %q", err, output.String())
	}
}

func TestCLIAbortsMissingToolResultsOnResume(t *testing.T) {
	for _, scenario := range []struct {
		name  string
		write bool
	}{
		{name: "before write"},
		{name: "after write with legacy session", write: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			workspace, sessionPath, args := sessionCLIArgs(t)
			path := filepath.Join(workspace, "task.txt")
			if err := os.WriteFile(path, []byte("todo"), 0600); err != nil {
				t.Fatal(err)
			}
			read := functionCall{Name: "read_file", Arguments: `{"path":"task.txt"}`}
			reply := message{Role: "assistant", ToolCalls: []toolCall{
				{ID: "read-before", Type: "function", Function: read},
				{ID: "edit-1", Type: "function", Function: functionCall{
					Name: "edit_file", Arguments: `{"path":"task.txt","old_text":"todo","new_text":"done"}`,
				}},
				{ID: "edit-queued", Type: "function", Function: functionCall{
					Name: "edit_file", Arguments: `{"path":"queued.txt","old_text":"","new_text":"queued"}`,
				}},
			}}
			saveInterruptedBatch(t, workspace, sessionPath, reply, scenario.write)

			saved, err := loadSession(sessionPath, workspace)
			if err != nil {
				t.Fatal(err)
			}
			wantRead := message{Role: "tool", ToolCallID: "read-before", Content: `{"result":"todo"}`}
			if !saved.Active || saved.Pending == nil || !reflect.DeepEqual(saved.Pending.Reply, reply) ||
				!reflect.DeepEqual(saved.Pending.Results, []message{wantRead}) {
				t.Fatalf("unexpected session before resume: %+v", saved)
			}
			wantContent := "todo"
			if scenario.write {
				wantContent = "done"
				legacy, err := json.Marshal(map[string]any{
					"workspace": saved.Workspace,
					"history":   saved.History,
					"active":    saved.Active,
					"pending": map[string]any{
						"reply":   saved.Pending.Reply,
						"results": saved.Pending.Results,
						"running": json.RawMessage(`{"call_id":"edit-1","state":{"before":"old digest","after":"new digest"}}`),
					},
				})
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(sessionPath, legacy, 0600); err != nil {
					t.Fatal(err)
				}
			}

			wantHistory := append(saved.History, reply, wantRead,
				message{Role: "tool", ToolCallID: "edit-1", Content: `{"error":"aborted"}`},
				message{Role: "tool", ToolCallID: "edit-queued", Content: `{"error":"aborted"}`},
			)
			interrupted := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
				defer request.Body.Close()
				persisted, err := loadSession(sessionPath, workspace)
				if err != nil {
					t.Fatal(err)
				}
				if !persisted.Active || persisted.Pending != nil || !reflect.DeepEqual(persisted.History, wantHistory) {
					t.Fatalf("model request started before the results were persisted: %+v", persisted)
				}
				return nil, context.Canceled
			})}
			resumeArgs := append(args, "-resume")
			if err := run(context.Background(), resumeArgs, strings.NewReader(""), io.Discard, io.Discard, interrupted); !errors.Is(err, context.Canceled) {
				t.Fatalf("first resumed model request returned %v", err)
			}

			check := message{Role: "assistant", ToolCalls: []toolCall{{ID: "check-state", Type: "function", Function: read}}}
			checkedResult := message{Role: "tool", ToolCallID: "check-state", Content: `{"result":"` + wantContent + `"}`}
			wantCheckedHistory := append(wantHistory, check, checkedResult)
			answer := message{Role: "assistant", Content: "checked"}
			requests := 0
			client := scriptedModel(t, func(sent chatRequest) message {
				requests++
				switch requests {
				case 1:
					if !reflect.DeepEqual(sent.Messages, wantHistory) {
						t.Fatalf("unexpected resumed model history: %+v", sent.Messages)
					}
					return check
				case 2:
					if !reflect.DeepEqual(sent.Messages, wantCheckedHistory) {
						t.Fatalf("unexpected history after the new read: %+v", sent.Messages)
					}
				default:
					t.Fatal("unexpected additional model request")
				}
				return answer
			})
			var output bytes.Buffer
			if err := run(context.Background(), resumeArgs, strings.NewReader(""), &output, io.Discard, client); err != nil || requests != 2 || output.String() != "checked\n" {
				t.Fatalf("resume returned %v after %d requests with output %q", err, requests, output.String())
			}
			content, err := os.ReadFile(path)
			if err != nil || string(content) != wantContent {
				t.Fatalf("file = %q, err = %v, want %q", content, err, wantContent)
			}
			if _, err := os.Stat(filepath.Join(workspace, "queued.txt")); !os.IsNotExist(err) {
				t.Fatalf("queued edit should not create its file: %v", err)
			}
			saved, err = loadSession(sessionPath, workspace)
			if err != nil {
				t.Fatal(err)
			}
			if saved.Active || saved.Pending != nil || !reflect.DeepEqual(saved.History, append(wantCheckedHistory, answer)) {
				t.Fatalf("unexpected final saved conversation: %+v", saved)
			}
		})
	}
}

func saveInterruptedBatch(t *testing.T, workspace, sessionPath string, reply message, write bool) {
	t.Helper()
	root, err := os.OpenRoot(workspace)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	s, lock, err := openSession(sessionPath, workspace)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entries := fileTools(root)
	for i, entry := range entries {
		if entry.definition.Name == "edit_file" {
			entries[i].execute = func(ctx context.Context, args json.RawMessage) (string, error) {
				if write {
					if _, err := entry.execute(ctx, args); err != nil {
						t.Fatal(err)
					}
				}
				cancel()
				return "", ctx.Err()
			}
		}
	}
	tools, err := newToolRegistry(entries...)
	if err != nil {
		t.Fatal(err)
	}
	client := chatClient{
		baseURL: "https://model.example/v1",
		model:   "test-model",
		http:    scriptedModel(t, func(chatRequest) message { return reply }),
	}
	if _, err := s.runTurn(ctx, client, tools, "更新状态", 1, io.Discard); err != context.Canceled {
		t.Fatalf("interrupted turn returned %v", err)
	}
}
