package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mattermost/mattermost/server/public/plugin"
)

type fakePluginAPI struct {
	plugin.API
	cfg *configuration
	err error
}

func newPluginWithAPI(api plugin.API) *Plugin {
	p := &Plugin{}
	p.API = api
	return p
}

func (f *fakePluginAPI) LoadPluginConfiguration(dest any) error {
	if f.err != nil {
		return f.err
	}
	dst, ok := dest.(*configuration)
	if !ok {
		return errors.New("unexpected configuration destination type")
	}
	if f.cfg != nil {
		*dst = *f.cfg.Clone()
	} else {
		*dst = configuration{}
	}
	return nil
}

func TestConfigurationDefaults(t *testing.T) {
	cfg := &configuration{GiphyAPIKey: "key"}
	cfg.applyDefaults()
	if cfg.Rating != "g" {
		t.Errorf("Rating = %q, want g", cfg.Rating)
	}
	if cfg.Language != "en" {
		t.Errorf("Language = %q, want en", cfg.Language)
	}
	if cfg.PostRendition != "downsized_large" {
		t.Errorf("PostRendition = %q, want downsized_large", cfg.PostRendition)
	}
	if cfg.PreviewRendition != "fixed_width_small" {
		t.Errorf("PreviewRendition = %q, want fixed_width_small", cfg.PreviewRendition)
	}
	if err := cfg.validate(); err != nil {
		t.Errorf("validate() = %v, want nil", err)
	}
}

func TestConfigurationValidation(t *testing.T) {
	valid := func() *configuration {
		return &configuration{
			Provider:         "giphy",
			KlipyFilter:      "high",
			GiphyAPIKey:      "key",
			Rating:           "g",
			Language:         "en",
			PostRendition:    "downsized_large",
			PreviewRendition: "fixed_width_small",
		}
	}

	tests := []struct {
		name    string
		mutate  func(*configuration)
		wantErr bool
	}{
		{name: "defaults", mutate: func(c *configuration) {}, wantErr: false},
		{name: "empty key allowed", mutate: func(c *configuration) { c.GiphyAPIKey = "" }, wantErr: false},
		{name: "rating pg", mutate: func(c *configuration) { c.Rating = "pg" }, wantErr: false},
		{name: "rating pg-13", mutate: func(c *configuration) { c.Rating = "pg-13" }, wantErr: false},
		{name: "rating r", mutate: func(c *configuration) { c.Rating = "r" }, wantErr: false},
		{name: "rating none", mutate: func(c *configuration) { c.Rating = "none" }, wantErr: false},
		{name: "invalid provider", mutate: func(c *configuration) { c.Provider = "unknown" }, wantErr: true},
		{name: "invalid KLIPY filter", mutate: func(c *configuration) { c.KlipyFilter = "pg" }, wantErr: true},
		{name: "invalid rating", mutate: func(c *configuration) { c.Rating = "x" }, wantErr: true},
		{name: "rating empty invalid before defaults", mutate: func(c *configuration) { c.Rating = "" }, wantErr: true},
		{name: "language fr", mutate: func(c *configuration) { c.Language = "fr" }, wantErr: false},
		{name: "language ko", mutate: func(c *configuration) { c.Language = "ko" }, wantErr: false},
		{name: "invalid language", mutate: func(c *configuration) { c.Language = "xx" }, wantErr: true},
		{name: "post downsized", mutate: func(c *configuration) { c.PostRendition = "downsized" }, wantErr: false},
		{name: "post original", mutate: func(c *configuration) { c.PostRendition = "original" }, wantErr: false},
		{name: "invalid post rendition", mutate: func(c *configuration) { c.PostRendition = "fixed_height_small" }, wantErr: true},
		{name: "preview fixed_width", mutate: func(c *configuration) { c.PreviewRendition = "fixed_width" }, wantErr: false},
		{name: "invalid preview rendition", mutate: func(c *configuration) { c.PreviewRendition = "original" }, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := valid()
			tt.mutate(cfg)
			err := cfg.validate()
			if tt.wantErr && err == nil {
				t.Fatal("validate() = nil, want error")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("validate() = %v, want nil", err)
			}
		})
	}
}

func TestOnConfigurationChangeEmptyKeyAllowsActivation(t *testing.T) {
	p := newPluginWithAPI(&fakePluginAPI{})
	if err := p.OnConfigurationChange(); err != nil {
		t.Fatalf("OnConfigurationChange() = %v, want nil", err)
	}
	cfg := p.getConfiguration()
	if cfg.Rating != "g" || cfg.Language != "en" || cfg.PostRendition != "downsized_large" || cfg.PreviewRendition != "fixed_width_small" {
		t.Errorf("defaults not applied: %#v", cfg)
	}
	if p.giphy != nil {
		t.Errorf("giphy client = %#v, want nil when key is empty", p.giphy)
	}
}

func TestOnConfigurationChangeBuildsAndReloadsClient(t *testing.T) {
	api := &fakePluginAPI{cfg: &configuration{
		GiphyAPIKey:      "key-1",
		Rating:           "pg-13",
		Language:         "fr",
		PostRendition:    "downsized",
		PreviewRendition: "fixed_width",
	}}
	p := newPluginWithAPI(api)
	if err := p.OnConfigurationChange(); err != nil {
		t.Fatalf("OnConfigurationChange() = %v, want nil", err)
	}
	cfg := p.getConfiguration()
	if cfg.GiphyAPIKey != "key-1" || cfg.Rating != "pg-13" || cfg.Language != "fr" || cfg.PostRendition != "downsized" || cfg.PreviewRendition != "fixed_width" {
		t.Errorf("configuration = %#v", cfg)
	}
	if p.giphy == nil {
		t.Fatal("giphy client is nil with key configured")
	}
	firstClient := p.giphy

	api.cfg = &configuration{GiphyAPIKey: "key-2", Rating: "r"}
	if err := p.OnConfigurationChange(); err != nil {
		t.Fatalf("reload OnConfigurationChange() = %v, want nil", err)
	}
	if p.giphy == nil {
		t.Fatal("giphy client is nil after reload")
	}
	if p.giphy == firstClient {
		t.Error("giphy client was not rebuilt on configuration change")
	}
	cfg = p.getConfiguration()
	if cfg.Rating != "r" || cfg.Language != "en" || cfg.PostRendition != "downsized_large" || cfg.PreviewRendition != "fixed_width_small" {
		t.Errorf("reloaded defaults/config = %#v", cfg)
	}

	api.cfg = &configuration{}
	if err := p.OnConfigurationChange(); err != nil {
		t.Fatalf("clear OnConfigurationChange() = %v, want nil", err)
	}
	if p.giphy != nil {
		t.Error("giphy client should be nil after key was cleared")
	}
}

func TestOnConfigurationChangeErrors(t *testing.T) {
	t.Run("load error", func(t *testing.T) {
		p := newPluginWithAPI(&fakePluginAPI{err: errors.New("boom")})
		err := p.OnConfigurationChange()
		if err == nil || !strings.Contains(err.Error(), "failed to load plugin configuration") {
			t.Fatalf("OnConfigurationChange() = %v, want wrapped load error", err)
		}
	})

	t.Run("invalid config keeps previous configuration", func(t *testing.T) {
		api := &fakePluginAPI{cfg: &configuration{GiphyAPIKey: "good", Rating: "g"}}
		p := newPluginWithAPI(api)
		if err := p.OnConfigurationChange(); err != nil {
			t.Fatalf("initial OnConfigurationChange() = %v", err)
		}

		api.cfg = &configuration{GiphyAPIKey: "good", Rating: "invalid"}
		if err := p.OnConfigurationChange(); err == nil {
			t.Fatal("OnConfigurationChange() = nil, want validation error")
		}
		cfg := p.getConfiguration()
		if cfg.GiphyAPIKey != "good" || cfg.Rating != "g" {
			t.Errorf("previous configuration was not preserved: %#v", cfg)
		}
		if p.giphy == nil {
			t.Error("previous giphy client was cleared on invalid config")
		}
	})
}

func TestConfigurationAllSupportedLanguages(t *testing.T) {
	for _, lang := range []string{"en", "es", "fr", "de", "pt", "it", "ja", "zh", "ko"} {
		cfg := &configuration{
			GiphyAPIKey:      "key",
			Rating:           "g",
			Language:         lang,
			PostRendition:    "downsized_large",
			PreviewRendition: "fixed_width_small",
		}
		cfg.applyDefaults()
		if err := cfg.validate(); err != nil {
			t.Errorf("language %q: validate() = %v, want nil", lang, err)
		}
	}
}

func TestConcurrentConfigurationReload(t *testing.T) {
	api := &fakePluginAPI{}
	p := newPluginWithAPI(api)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := range 200 {
			api.cfg = &configuration{}
			if i%2 == 0 {
				api.cfg.GiphyAPIKey = "mock"
			}
			if err := p.OnConfigurationChange(); err != nil {
				t.Error(err)
			}
		}
	}()
	for range 200 {
		// Cancellation exercises the real client without contacting GIPHY.
		if client := p.giphyClient(); client != nil {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			_, _ = fetchGifs(ctx, client, "cats", 0)
		}
	}
	<-done
	if p.giphyClient() != nil {
		t.Fatal("client retained after removing key")
	}
}
