package main

import (
	"encoding/json"
	"net/http"
	"strings"
)

type configResponse struct {
	Provider         string `json:"provider"`
	APIKey           string `json:"apiKey"`
	Rating           string `json:"rating"`
	Language         string `json:"language"`
	PreviewRendition string `json:"previewRendition"`
	PostRendition    string `json:"postRendition"`
	ClickBehavior    string `json:"clickBehavior"`
}

type errorResponse struct {
	Error    string `json:"error"`
	Provider string `json:"provider,omitempty"`
}

func (p *Plugin) handleConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")

	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: "method_not_allowed"})
		return
	}

	if strings.TrimSpace(r.Header.Get("Mattermost-User-Id")) == "" {
		writeJSON(w, http.StatusUnauthorized, errorResponse{Error: "unauthorized"})
		return
	}

	cfg := p.getConfiguration()
	provider, key, filter := "giphy", cfg.GiphyAPIKey, cfg.Rating
	if cfg.Provider == "klipy" {
		provider, key, filter = "klipy", cfg.KlipyAPIKey, cfg.KlipyFilter
	}
	if key == "" {
		body := errorResponse{Error: "not_configured"}
		if provider == "klipy" {
			body.Provider = provider
		}
		writeJSON(w, http.StatusServiceUnavailable, body)
		return
	}

	writeJSON(w, http.StatusOK, configResponse{
		Provider:         provider,
		APIKey:           key,
		Rating:           filter,
		Language:         cfg.Language,
		PreviewRendition: cfg.PreviewRendition,
		PostRendition:    cfg.PostRendition,
		ClickBehavior:    "insert",
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
