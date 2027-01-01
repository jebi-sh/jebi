package providers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"terminal/core/llm"
	"terminal/core/llm/config"
)

// LocalProvider talks directly to local servers that expose the OpenAI API
// without requiring an Ollama daemon or a translation bridge.
type LocalProvider struct {
	client *llm.StreamClient
	model  string
}

func NewLocalProvider(cfg config.Config) llm.Provider {
	u, err := url.Parse(strings.TrimSpace(cfg.EndpointURL))
	if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(u.Scheme != "http" && u.Scheme != "https") || strings.TrimSpace(cfg.Model) == "" {
		return nil
	}
	switch u.Hostname() {
	case "localhost", "127.0.0.1", "::1":
	default:
		return nil
	}
	switch strings.TrimSuffix(u.Path, "/") {
	case "", "/v1":
	default:
		return nil
	}
	base := u.Scheme + "://" + u.Host
	return &LocalProvider{client: llm.NewLocalStreamClient(base, cfg.Model), model: cfg.Model}
}

func (*LocalProvider) Name() string { return "openai-local" }

func (p *LocalProvider) IsAvailable() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	resp, err := p.client.ListModels(ctx)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&list); err != nil {
		return false
	}
	for _, m := range list.Data {
		if m.ID == p.model {
			return true
		}
	}
	return false
}

func (p *LocalProvider) StreamQuery(ctx context.Context, req llm.QueryRequest) (<-chan llm.ResponseChunk, error) {
	return p.client.Stream(ctx, llm.BuildMessages(req))
}

func (p *LocalProvider) StreamMessages(ctx context.Context, msgs []llm.ChatMessage) (<-chan llm.ResponseChunk, error) {
	return p.client.Stream(ctx, msgs)
}
