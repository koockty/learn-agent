package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

type tool struct {
	definition functionDefinition
	execute    func(context.Context, json.RawMessage) (string, error)
}

type toolRegistry struct {
	definitions []toolDefinition
	byName      map[string]tool
}

func newToolRegistry(tools ...tool) (toolRegistry, error) {
	registry := toolRegistry{
		definitions: make([]toolDefinition, 0, len(tools)),
		byName:      make(map[string]tool, len(tools)),
	}
	for _, entry := range tools {
		name := entry.definition.Name
		if name == "" {
			return toolRegistry{}, errors.New("tool name is required")
		}
		if _, exists := registry.byName[name]; exists {
			return toolRegistry{}, fmt.Errorf("duplicate tool %q", name)
		}
		if entry.execute == nil {
			return toolRegistry{}, fmt.Errorf("tool %q requires an execution function", name)
		}
		registry.byName[name] = entry
		registry.definitions = append(registry.definitions, toolDefinition{
			Type:     "function",
			Function: entry.definition,
		})
	}
	return registry, nil
}

func (r toolRegistry) lookup(call toolCall) (tool, error) {
	if call.Type != "function" {
		return tool{}, fmt.Errorf("unsupported tool call type %q", call.Type)
	}
	entry, ok := r.byName[call.Function.Name]
	if !ok {
		return tool{}, fmt.Errorf("unknown tool %q", call.Function.Name)
	}
	return entry, nil
}
