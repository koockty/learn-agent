package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	client := &http.Client{Timeout: 90 * time.Second}
	if err := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr, client); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, input io.Reader, output, diagnostics io.Writer, httpClient *http.Client) error {
	flags := flag.NewFlagSet("go-agent", flag.ContinueOnError)
	flags.SetOutput(diagnostics)
	workspace := flags.String("workspace", ".", "directory the file tools may access")
	maxSteps := flags.Int("max-steps", 12, "maximum number of model requests")
	trace := flags.Bool("trace", false, "print tool names and outcomes to stderr")
	sessionPath := flags.String("session", "", "path to a saved conversation")
	resume := flags.Bool("resume", false, "continue the unfinished turn in -session")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: go-agent [flags] <task>\n       go-agent -session <file> [-resume]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	task := strings.TrimSpace(strings.Join(flags.Args(), " "))
	if *resume && (*sessionPath == "" || task != "") {
		return errors.New("-resume requires -session and takes no new task")
	}
	if *maxSteps < 1 || (*sessionPath == "" && task == "") {
		flags.Usage()
		return errors.New("a task or -session, and a positive -max-steps value, are required")
	}

	config, err := loadModelConfig()
	if err != nil {
		return err
	}
	if config.Model == "" {
		return fmt.Errorf("set model in %s or set OPENAI_MODEL to a model that supports tool calling", modelConfigFile)
	}
	if strings.TrimRight(config.BaseURL, "/") == defaultModelBaseURL && config.APIKey == "" {
		return fmt.Errorf("set api_key in %s to use the OpenAI endpoint, or set OPENAI_API_KEY with both YAML fields empty", modelConfigFile)
	}

	workdir := *workspace
	if *sessionPath != "" {
		var err error
		workdir, err = filepath.Abs(workdir)
		if err != nil {
			return fmt.Errorf("locate workspace: %w", err)
		}
		workdir, err = filepath.EvalSymlinks(workdir)
		if err != nil {
			return fmt.Errorf("resolve workspace: %w", err)
		}
	}
	root, err := os.OpenRoot(workdir)
	if err != nil {
		return fmt.Errorf("open workspace: %w", err)
	}
	defer root.Close()
	tools, err := newToolRegistry(fileTools(root)...)
	if err != nil {
		return fmt.Errorf("register tools: %w", err)
	}

	client := chatClient{
		http:    httpClient,
		baseURL: config.BaseURL,
		apiKey:  config.APIKey,
		model:   config.Model,
	}
	var log io.Writer = io.Discard
	if *trace {
		log = diagnostics
	}
	if *sessionPath == "" {
		answer, err := runAgent(ctx, client, tools, task, *maxSteps, log)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(output, answer)
		return err
	}

	s, lock, err := openSession(*sessionPath, workdir)
	if err != nil {
		return err
	}
	defer lock.Close()
	if s.Active && !*resume {
		return errors.New("the session has an unfinished turn; use -resume before sending a new message")
	}
	if task == "" && !*resume {
		err = runConversation(ctx, input, output, diagnostics, func(task string) (string, error) {
			return s.runTurn(ctx, client, tools, task, *maxSteps, log)
		})
	} else {
		var answer string
		if *resume {
			answer, err = s.continueTurn(ctx, client, tools, *maxSteps, log)
		} else {
			answer, err = s.runTurn(ctx, client, tools, task, *maxSteps, log)
		}
		if err == nil {
			_, err = fmt.Fprintln(output, answer)
		}
	}
	if err != nil && s.Active && !*resume {
		return fmt.Errorf("%w; use -session %q -resume to continue", err, *sessionPath)
	}
	return err
}

func runConversation(ctx context.Context, input io.Reader, output, diagnostics io.Writer, turn func(string) (string, error)) error {
	reader := bufio.NewReader(input)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := fmt.Fprint(diagnostics, "> "); err != nil {
			return err
		}
		line, readErr := readConversationLine(ctx, reader)
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return readErr
		}
		if task := strings.TrimSpace(line); task != "" {
			answer, err := turn(task)
			if err != nil {
				return err
			}
			if _, err := fmt.Fprintln(output, answer); err != nil {
				return err
			}
		}
		if errors.Is(readErr, io.EOF) {
			return nil
		}
	}
}

func readConversationLine(ctx context.Context, reader *bufio.Reader) (string, error) {
	type inputResult struct {
		line string
		err  error
	}
	ready := make(chan inputResult, 1)
	go func() {
		line, err := reader.ReadString('\n')
		ready <- inputResult{line: line, err: err}
	}()
	select {
	case result := <-ready:
		return result.line, result.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}
