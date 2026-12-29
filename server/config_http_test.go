package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func configuredPlugin() *Plugin {
	p := &Plugin{}
	p.setConfiguration(&configuration{
		GiphyAPIKey:      "test-api-key",
		Rating:           "pg",
		Language:         "fr",
		PostRendition:    "downsized",
		PreviewRendition: "fixed_width",
	})
	return p
}

func TestHandleConfigAuth(t *testing.T) {
	p := configuredPlugin()
	req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	rec := httptest.NewRecorder()
	p.handleConfig(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
}

func TestHandleConfigMethodNotAllowed(t *testing.T) {
	p := configuredPlugin()
	req := httptest.NewRequest(http.MethodPost, "/api/config", nil)
	req.Header.Set("Mattermost-User-Id", "user-1")
	rec := httptest.NewRecorder()
	p.handleConfig(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
	if got := rec.Header().Get("Allow"); got != http.MethodGet {
		t.Errorf("Allow = %q, want GET", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
}

func TestHandleConfigNotConfigured(t *testing.T) {
	tests := []struct {
		name string
		p    *Plugin
	}{
		{name: "empty key", p: func() *Plugin {
			p := &Plugin{}
			p.setConfiguration(&configuration{Rating: "g", Language: "en", PostRendition: "downsized_large", PreviewRendition: "fixed_width_small"})
			return p
		}()},
		{name: "no configuration loaded", p: &Plugin{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
			req.Header.Set("Mattermost-User-Id", "user-1")
			rec := httptest.NewRecorder()
			tt.p.handleConfig(rec, req)

			if rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("status = %d, want 503", rec.Code)
			}
			if !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
				t.Errorf("Content-Type = %q, want application/json", rec.Header().Get("Content-Type"))
			}
			var body map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if len(body) != 1 || body["error"] != "not_configured" {
				t.Errorf("body = %#v, want error=not_configured", body)
			}
		})
	}
}

func TestHandleConfigSuccess(t *testing.T) {
	p := configuredPlugin()
	req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	req.Header.Set("Mattermost-User-Id", "user-1")
	rec := httptest.NewRecorder()
	p.handleConfig(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", got)
	}

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	want := map[string]any{
		"provider":         "giphy",
		"apiKey":           "test-api-key",
		"rating":           "pg",
		"language":         "fr",
		"previewRendition": "fixed_width",
		"postRendition":    "downsized",
		"clickBehavior":    "insert",
	}
	if len(body) != len(want) {
		t.Errorf("body has %d fields, want %d: %#v", len(body), len(want), body)
	}
	for key, wantValue := range want {
		if body[key] != wantValue {
			t.Errorf("body[%q] = %#v, want %#v", key, body[key], wantValue)
		}
	}
}

func TestHandleHTTPConfigRoute(t *testing.T) {
	p := configuredPlugin()
	req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	req.Header.Set("Mattermost-User-Id", "user-1")
	rec := httptest.NewRecorder()
	p.handleHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

func TestHandleConfigFollowsConfigurationReload(t *testing.T) {
	api := &fakePluginAPI{}
	p := newPluginWithAPI(api)

	if err := p.OnConfigurationChange(); err != nil {
		t.Fatalf("initial OnConfigurationChange() = %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	req.Header.Set("Mattermost-User-Id", "user-1")
	rec := httptest.NewRecorder()
	p.handleConfig(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status with empty key = %d, want 503", rec.Code)
	}

	api.cfg = &configuration{GiphyAPIKey: "loaded-key"}
	if err := p.OnConfigurationChange(); err != nil {
		t.Fatalf("configured OnConfigurationChange() = %v", err)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/config", nil)
	req.Header.Set("Mattermost-User-Id", "user-1")
	rec = httptest.NewRecorder()
	p.handleConfig(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status with configured key = %d, want 200", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["apiKey"] != "loaded-key" || body["rating"] != "g" || body["language"] != "en" || body["previewRendition"] != "fixed_width_small" || body["postRendition"] != "downsized_large" || body["clickBehavior"] != "insert" || body["provider"] != "giphy" {
		t.Errorf("unexpected config response after reload: %#v", body)
	}

	api.cfg = &configuration{}
	if err := p.OnConfigurationChange(); err != nil {
		t.Fatalf("cleared OnConfigurationChange() = %v", err)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/config", nil)
	req.Header.Set("Mattermost-User-Id", "user-1")
	rec = httptest.NewRecorder()
	p.handleConfig(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status after key cleared = %d, want 503", rec.Code)
	}
}

func TestWebProviderSwitch(t *testing.T) {
	api := &fakePluginAPI{cfg: &configuration{GiphyAPIKey: "mobile-key", KlipyAPIKey: "  web-key  ", Provider: "klipy"}}
	p := newPluginWithAPI(api)
	get := func() *httptest.ResponseRecorder {
		t.Helper()
		if err := p.OnConfigurationChange(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
		req.Header.Set("Mattermost-User-Id", "u")
		rec := httptest.NewRecorder()
		p.handleConfig(rec, req)
		return rec
	}
	rec := get()
	var cfg configResponse
	if json.Unmarshal(rec.Body.Bytes(), &cfg) != nil || cfg.Provider != "klipy" || cfg.APIKey != "web-key" || cfg.Rating != "high" || strings.Contains(rec.Body.String(), "mobile-key") || p.giphyClient() == nil {
		t.Fatal("incorrect KLIPY configuration or missing mobile client")
	}
	api.cfg.KlipyAPIKey = ""
	rec = get()
	if rec.Code != 503 || strings.Contains(rec.Body.String(), "mobile-key") || !strings.Contains(rec.Body.String(), "klipy") {
		t.Fatal("missing KLIPY key must not fall back")
	}
	api.cfg.KlipyAPIKey = "web-key"
	api.cfg.Provider = ""
	rec = get()
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "web-key") || !strings.Contains(rec.Body.String(), "mobile-key") {
		t.Fatal("expected GIPHY default")
	}
	api.cfg.Provider = "klipy"
	api.cfg.GiphyAPIKey = ""
	if get().Code != 200 || p.giphyClient() != nil {
		t.Fatal("KLIPY key must not enable server-side requests")
	}
}
