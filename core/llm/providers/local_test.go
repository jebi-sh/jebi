package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"terminal/core/llm"
	"terminal/core/llm/config"
	"testing"
)

func TestLocalEndpoint(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/models", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[{"id":"local/fast"}]}`)
	})
	mux.HandleFunc("POST /v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model  string
			Stream bool
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Model != "local/fast" || !body.Stream {
			t.Errorf("unexpected chat request %+v", body)
		}
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"Hi"}}]}`)
		fmt.Fprintln(w, "data: [DONE]")
	})
	s := httptest.NewServer(mux)
	defer s.Close()
	cfg := config.Config{Model: "local/fast", EndpointURL: s.URL + "/v1/"}
	p := NewLocalProvider(cfg)
	if p == nil || !p.IsAvailable() {
		t.Fatal("expected a match without Ollama tags")
	}
	chunks, err := p.StreamMessages(context.Background(), []llm.ChatMessage{})
	if err != nil {
		t.Fatal(err)
	}
	if (<-chunks).Token != "Hi" {
		t.Fatal("missing streamed token")
	}
	for range chunks {
	}
	cfg.EndpointURL = s.URL
	cfg.Model = "local"
	if NewLocalProvider(cfg).IsAvailable() {
		t.Fatal("matched a partial model ID")
	}
}

func TestLocalEndpointRejectsRemoteOrAmbiguousURLs(t *testing.T) {
	for _, raw := range []string{"https://example.org", "http://localhost:8000/other", "http://localhost?key=x", "http://user@localhost", "http://127.0.0.1/#frag"} {
		if NewLocalProvider(config.Config{EndpointURL: raw, Model: "demo"}) != nil {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestLocalEndpointRefusesRedirects(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("unexpected redirect")
	}))
	defer target.Close()
	s := httptest.NewServer(http.RedirectHandler(target.URL, http.StatusTemporaryRedirect))
	defer s.Close()
	p := NewLocalProvider(config.Config{EndpointURL: s.URL, Model: "demo"})
	if p.IsAvailable() {
		t.Fatal("unexpected availability")
	}
	if _, err := p.StreamMessages(context.Background(), nil); err == nil {
		t.Fatal("expected a redirect error")
	}
}
