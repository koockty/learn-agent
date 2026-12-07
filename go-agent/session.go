package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type session struct {
	Workspace string     `json:"workspace"`
	History   []message  `json:"history"`
	Active    bool       `json:"active"`
	Pending   *toolBatch `json:"pending,omitempty"`

	path string
}

type toolBatch struct {
	Reply   message   `json:"reply"`
	Results []message `json:"results,omitempty"`
}

func newSession() *session {
	return &session{History: []message{{Role: "system", Content: systemPrompt}}}
}

func openSession(path, workspace string) (*session, *os.File, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, nil, err
	}
	lock, err := openSessionLock(path + ".lock")
	if err != nil {
		return nil, nil, fmt.Errorf("lock session %q: %w", path, err)
	}
	s, err := loadSession(path, workspace)
	if err != nil {
		lock.Close()
		return nil, nil, err
	}
	return s, lock, nil
}

func loadSession(path, workspace string) (*session, error) {
	s := newSession()
	s.path = path
	s.Workspace = workspace
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open session %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("session %q must be a regular file", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read session %q: %w", path, err)
	}
	var saved session
	if err := json.Unmarshal(data, &saved); err != nil {
		return nil, fmt.Errorf("decode session %q: %w", path, err)
	}
	if saved.Workspace != workspace {
		return nil, fmt.Errorf("session %q belongs to workspace %q; pass that directory with -workspace", path, saved.Workspace)
	}
	if err := saved.validate(); err != nil {
		return nil, fmt.Errorf("invalid session %q: %w", path, err)
	}
	saved.path = path
	return &saved, nil
}

func (s *session) validate() error {
	if len(s.History) == 0 || s.History[0].Role != "system" {
		return errors.New("missing conversation history")
	}
	batch := s.Pending
	if batch == nil {
		return nil
	}
	if !s.Active || batch.Reply.Role != "assistant" || len(batch.Results) >= len(batch.Reply.ToolCalls) {
		return errors.New("invalid pending tool batch")
	}
	if err := validateToolCalls(batch.Reply.ToolCalls); err != nil {
		return err
	}
	for i, result := range batch.Results {
		if result.Role != "tool" || result.ToolCallID != batch.Reply.ToolCalls[i].ID {
			return errors.New("tool result does not match its call")
		}
	}
	return nil
}

func (s *session) finishToolBatch() {
	s.History = append(s.History, s.Pending.Reply)
	s.History = append(s.History, s.Pending.Results...)
	s.Pending = nil
}

func (s *session) save() error {
	if s.path == "" {
		return nil
	}
	if err := s.write(); err != nil {
		return fmt.Errorf("save session %q: %w", s.path, err)
	}
	return nil
}

func (s *session) write() error {
	file, err := os.CreateTemp(filepath.Dir(s.path), ".go-agent-session-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := json.NewEncoder(file).Encode(s); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), s.path)
}
