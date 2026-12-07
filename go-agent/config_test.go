package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestCLIUsesYAMLWithoutExposingConfigThroughFileTools(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("OPENAI_MODEL", "env-test-model")
	t.Setenv("OPENAI_BASE_URL", "https://env.example/v1")
	t.Setenv("OPENAI_API_KEY", "env-test-key")
	const config = "base_url: 'https://yaml.example/v1/'\napi_key: 'yaml-test-key' # local credential\nmodel: 'yaml-test-model'\n"
	if err := os.WriteFile(modelConfigFile, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	requests := 0
	client := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		defer request.Body.Close()
		requests++
		if request.URL.String() != "https://yaml.example/v1/chat/completions" ||
			request.Header.Get("Authorization") != "Bearer yaml-test-key" {
			t.Fatalf("unexpected endpoint or credentials on request %d", requests)
		}
		var sent chatRequest
		if err := json.NewDecoder(request.Body).Decode(&sent); err != nil {
			t.Fatal(err)
		}
		if sent.Model != "yaml-test-model" {
			t.Fatalf("request used model %q, want yaml-test-model", sent.Model)
		}
		response := `{"choices":[{"message":{"role":"assistant","tool_calls":[
			{"id":"read","type":"function","function":{"name":"read_file","arguments":"{\"path\":\"config.yaml\"}"}},
			{"id":"edit","type":"function","function":{"name":"edit_file","arguments":"{\"path\":\"config.yaml\",\"old_text\":\"local credential\",\"new_text\":\"changed\"}"}}
		]}}]}`
		if requests == 2 {
			for _, result := range sent.Messages[len(sent.Messages)-2:] {
				if result.Role != "tool" || !strings.Contains(result.Content, "unavailable to file tools") {
					t.Fatalf("configuration file access was not blocked for call %s", result.ToolCallID)
				}
			}
			response = `{"choices":[{"message":{"role":"assistant","content":"done"}}]}`
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(response))}, nil
	})}
	var output bytes.Buffer
	if err := run(context.Background(), []string{"test task"}, strings.NewReader(""), &output, io.Discard, client); err != nil {
		t.Fatal(err)
	}
	if requests != 2 || output.String() != "done\n" {
		t.Fatalf("got %q after %d requests", output.String(), requests)
	}
	contents, err := os.ReadFile(modelConfigFile)
	if err != nil || string(contents) != config {
		t.Fatal("configuration file changed")
	}
}
