package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"go.yaml.in/yaml/v3"
)

const modelConfigFile = "config.yaml"
const defaultModelBaseURL = "https://api.openai.com/v1"

type modelConfig struct {
	BaseURL string `yaml:"base_url"`
	APIKey  string `yaml:"api_key"`
	Model   string `yaml:"model"`
}

func loadModelConfig() (modelConfig, error) {
	config, err := readModelConfig()
	if err != nil {
		return modelConfig{}, err
	}
	config.BaseURL = strings.TrimSpace(config.BaseURL)
	config.APIKey = strings.TrimSpace(config.APIKey)
	if config.BaseURL == "" && config.APIKey == "" {
		config.BaseURL = strings.TrimSpace(os.Getenv("OPENAI_BASE_URL"))
		config.APIKey = strings.TrimSpace(os.Getenv("OPENAI_API_KEY"))
	}
	if config.BaseURL == "" {
		config.BaseURL = defaultModelBaseURL
	}
	config.Model = strings.TrimSpace(config.Model)
	if config.Model == "" {
		config.Model = strings.TrimSpace(os.Getenv("OPENAI_MODEL"))
	}
	return config, nil
}

func readModelConfig() (modelConfig, error) {
	var config modelConfig
	file, err := os.Open(modelConfigFile)
	if errors.Is(err, os.ErrNotExist) {
		return config, nil
	}
	if err != nil {
		return config, fmt.Errorf("open model configuration: %w", err)
	}
	defer file.Close()

	decoder := yaml.NewDecoder(file)
	decoder.KnownFields(true)
	if err := decoder.Decode(&config); errors.Is(err, io.EOF) {
		return config, nil
	} else if err != nil {
		// YAML decoding errors can quote credentials from the file.
		return modelConfig{}, fmt.Errorf("invalid %s: expected a YAML mapping with base_url, api_key, and model strings", modelConfigFile)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return modelConfig{}, fmt.Errorf("invalid %s: expected a single YAML document", modelConfigFile)
	}
	return config, nil
}
