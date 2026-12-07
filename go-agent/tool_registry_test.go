package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestToolRegistryRejectsInvalidRegistrations(t *testing.T) {
	entry := tool{
		definition: functionDefinition{Name: "example", Parameters: json.RawMessage(`{"type":"object"}`)},
		execute:    func(context.Context, json.RawMessage) (string, error) { return "ok", nil },
	}
	for _, scenario := range []struct {
		name  string
		tools []tool
		want  string
	}{
		{name: "duplicate name", tools: []tool{entry, entry}, want: `duplicate tool "example"`},
		{name: "missing handler", tools: []tool{{definition: entry.definition}}, want: "requires an execution function"},
		{name: "missing name", tools: []tool{{execute: entry.execute}}, want: "tool name is required"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			registry, err := newToolRegistry(scenario.tools...)
			if err == nil || !strings.Contains(err.Error(), scenario.want) {
				t.Fatalf("registration error = %v, want %q", err, scenario.want)
			}
			if len(registry.definitions) != 0 || len(registry.byName) != 0 {
				t.Fatalf("failed registration returned a partial registry: %+v", registry)
			}
		})
	}
}
