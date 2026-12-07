package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

func fileTools(root *os.Root) []tool {
	return []tool{
		{
			definition: functionDefinition{
				Name:        "read_file",
				Description: "Read a UTF-8 text file inside the workspace.",
				Parameters: json.RawMessage(`{
					"type": "object",
					"properties": {"path": {"type": "string", "description": "Workspace-relative file path"}},
					"required": ["path"],
					"additionalProperties": false
				}`),
			},
			execute: func(_ context.Context, arguments json.RawMessage) (string, error) {
				return runReadFile(root, arguments)
			},
		},
		{
			definition: functionDefinition{
				Name:        "edit_file",
				Description: "Replace one exact occurrence in a UTF-8 text file. Read any existing file with read_file before editing it. Use an empty old_text to create a file or fill an empty file. Parent directories must exist.",
				Parameters: json.RawMessage(`{
					"type": "object",
					"properties": {
						"path": {"type": "string", "description": "Workspace-relative file path"},
						"old_text": {"type": "string", "description": "Exact text to replace, including whitespace"},
						"new_text": {"type": "string", "description": "Replacement text, or an empty string to remove the match"}
					},
					"required": ["path", "old_text", "new_text"],
					"additionalProperties": false
				}`),
			},
			execute: func(_ context.Context, arguments json.RawMessage) (string, error) {
				return runEditFile(root, arguments)
			},
		},
	}
}

const maxFileSize = 64 << 10

func runReadFile(root *os.Root, arguments json.RawMessage) (string, error) {
	var args struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(arguments, &args); err != nil {
		return "", fmt.Errorf("invalid tool arguments: %w", err)
	}
	path, err := fileToolPath(args.Path)
	if err != nil {
		return "", err
	}
	content, _, err := readTextFile(root, path)
	return content, err
}

type editArguments struct {
	Path    string  `json:"path"`
	OldText *string `json:"old_text"`
	NewText *string `json:"new_text"`
}

func runEditFile(root *os.Root, arguments json.RawMessage) (string, error) {
	args, err := parseEditArguments(arguments)
	if err != nil {
		return "", err
	}
	target, err := openEditTarget(root, args.Path)
	if err != nil {
		return "", err
	}
	defer target.dir.Close()

	updated, err := editContents(target.content, *args.OldText, *args.NewText)
	if err != nil {
		return "", err
	}
	return target.write(updated)
}

func parseEditArguments(arguments json.RawMessage) (editArguments, error) {
	var args editArguments
	if err := json.Unmarshal(arguments, &args); err != nil {
		return editArguments{}, fmt.Errorf("invalid tool arguments: %w", err)
	}
	path, err := fileToolPath(args.Path)
	if err != nil {
		return editArguments{}, err
	}
	if args.OldText == nil || args.NewText == nil {
		return editArguments{}, errors.New("edit_file requires old_text and new_text strings")
	}
	args.Path = path
	return args, nil
}

func fileToolPath(path string) (string, error) {
	cleaned := filepath.Clean(path)
	if !filepath.IsLocal(path) || cleaned == "." {
		return "", errors.New("path must name a file inside the workspace")
	}
	return cleaned, nil
}

func readTextFile(root *os.Root, path string) (string, fs.FileInfo, error) {
	info, err := root.Lstat(path)
	if err != nil {
		return "", nil, err
	}
	if !info.Mode().IsRegular() {
		return "", nil, errors.New("path must name a regular file")
	}
	file, err := root.Open(path)
	if err != nil {
		return "", nil, err
	}
	defer file.Close()
	openedInfo, err := file.Stat()
	if err != nil {
		return "", nil, err
	}
	if !os.SameFile(info, openedInfo) {
		return "", nil, errors.New("file changed while opening it")
	}
	configInfo, err := os.Stat(modelConfigFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", nil, errors.New("cannot check the model configuration file")
	}
	if configInfo != nil && os.SameFile(configInfo, openedInfo) {
		return "", nil, errors.New("the model configuration file is unavailable to file tools")
	}
	content, err := io.ReadAll(io.LimitReader(file, maxFileSize+1))
	if err != nil {
		return "", nil, err
	}
	if len(content) > maxFileSize {
		return "", nil, errors.New("file exceeds 64 KiB")
	}
	if !utf8.Valid(content) || bytes.IndexByte(content, 0) >= 0 {
		return "", nil, errors.New("file must contain UTF-8 text")
	}
	return string(content), openedInfo, nil
}

type editTarget struct {
	dir     *os.Root
	path    string
	content string
	info    fs.FileInfo
}

func openEditTarget(root *os.Root, path string) (editTarget, error) {
	dir, err := root.OpenRoot(filepath.Dir(path))
	if err != nil {
		return editTarget{}, fmt.Errorf("open directory for %q: %w", path, err)
	}
	content, info, err := readTextFile(dir, filepath.Base(path))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		dir.Close()
		return editTarget{}, fmt.Errorf("read %q: %w", path, err)
	}
	return editTarget{dir: dir, path: path, content: content, info: info}, nil
}

func (t editTarget) write(updated string) (string, error) {
	if err := writeTextFile(t.dir, filepath.Base(t.path), updated, t.info); err != nil {
		return "", err
	}
	return fmt.Sprintf("Updated %q.", t.path), nil
}

func editContents(content, oldText, newText string) (string, error) {
	var updated string
	if oldText == "" {
		if content != "" {
			return "", errors.New("empty old_text requires a missing or empty file")
		}
		updated = newText
	} else {
		start := strings.Index(content, oldText)
		if start < 0 {
			return "", errors.New("old_text was not found")
		}
		if strings.Contains(content[start+1:], oldText) {
			return "", errors.New("old_text matches more than once; include more context")
		}
		updated = content[:start] + newText + content[start+len(oldText):]
	}
	if len(updated) > maxFileSize {
		return "", errors.New("updated file exceeds 64 KiB")
	}
	if strings.IndexByte(updated, 0) >= 0 {
		return "", errors.New("updated file must contain UTF-8 text")
	}
	return updated, nil
}

func writeTextFile(dir *os.Root, name, content string, original fs.FileInfo) error {
	// Stage the complete edit in the same directory before publishing it.
	tempName := ".go-agent-" + rand.Text()
	temp, err := dir.OpenFile(tempName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer dir.Remove(tempName)
	defer temp.Close()

	if _, err := temp.WriteString(content); err != nil {
		return err
	}
	if original != nil {
		if err := temp.Chmod(original.Mode().Perm()); err != nil {
			return err
		}
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if original == nil {
		// Publishing with Link fails if another process has created the target.
		return dir.Link(tempName, name)
	}
	current, err := dir.Lstat(name)
	if err != nil {
		return err
	}
	if !os.SameFile(original, current) || original.Size() != current.Size() ||
		!original.ModTime().Equal(current.ModTime()) || original.Mode() != current.Mode() {
		return errors.New("file changed during editing; read it again")
	}
	return dir.Rename(tempName, name)
}
