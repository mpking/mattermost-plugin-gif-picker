package main

import (
	"strings"

	"github.com/pkg/errors"

	"github.com/mpking/mattermost-plugin-gif-picker/server/giphy"
)

var supportedLanguages = map[string]bool{
	"en": true,
	"es": true,
	"fr": true,
	"de": true,
	"pt": true,
	"it": true,
	"ja": true,
	"zh": true,
	"ko": true,
}

type configuration struct {
	Provider         string
	KlipyAPIKey      string
	KlipyFilter      string
	GiphyAPIKey      string
	Rating           string
	Language         string
	PostRendition    string
	PreviewRendition string
}

func (c *configuration) Clone() *configuration {
	clone := *c
	return &clone
}

func (c *configuration) applyDefaults() {
	if c.Provider == "" {
		c.Provider = "giphy"
	}
	if c.KlipyFilter == "" {
		c.KlipyFilter = "high"
	}
	if c.Rating == "" {
		c.Rating = "g"
	}
	if c.Language == "" {
		c.Language = "en"
	}
	if c.PostRendition == "" {
		c.PostRendition = "downsized_large"
	}
	if c.PreviewRendition == "" {
		c.PreviewRendition = "fixed_width_small"
	}
}

func (c *configuration) validate() error {
	switch c.Provider {
	case "giphy", "klipy":
	default:
		return errors.New("Provider must be giphy or klipy")
	}
	switch c.KlipyFilter {
	case "high", "medium", "low", "off":
	default:
		return errors.New("KlipyFilter must be high, medium, low or off")
	}
	switch c.Rating {
	case "g", "pg", "pg-13", "r", "none":
	default:
		return errors.New("Rating must be one of g, pg, pg-13, r, none")
	}
	if !supportedLanguages[c.Language] {
		return errors.New("Language must be one of en, es, fr, de, pt, it, ja, zh, ko")
	}
	switch c.PostRendition {
	case "downsized_large", "downsized", "original":
	default:
		return errors.New("PostRendition must be one of downsized_large, downsized, original")
	}
	switch c.PreviewRendition {
	case "fixed_width_small", "fixed_width":
	default:
		return errors.New("PreviewRendition must be one of fixed_width_small, fixed_width")
	}
	return nil
}

func (p *Plugin) getConfiguration() *configuration {
	p.configurationLock.RLock()
	defer p.configurationLock.RUnlock()

	if p.configuration == nil {
		return &configuration{}
	}
	return p.configuration
}

func (p *Plugin) setConfiguration(cfg *configuration) {
	var client giphy.Client
	if cfg.GiphyAPIKey != "" {
		client = giphy.NewClient(cfg.GiphyAPIKey, cfg.Rating, cfg.Language, cfg.PreviewRendition, cfg.PostRendition)
	}
	p.configurationLock.Lock()
	p.configuration, p.giphy = cfg, client
	p.configurationLock.Unlock()
}

func (p *Plugin) giphyClient() giphy.Client {
	p.configurationLock.RLock()
	defer p.configurationLock.RUnlock()
	return p.giphy
}

func (p *Plugin) OnConfigurationChange() error {
	cfg := new(configuration)
	if err := p.API.LoadPluginConfiguration(cfg); err != nil {
		return errors.Wrap(err, "failed to load plugin configuration")
	}
	cfg.applyDefaults()
	cfg.KlipyAPIKey = strings.TrimSpace(cfg.KlipyAPIKey)
	cfg.GiphyAPIKey = strings.TrimSpace(cfg.GiphyAPIKey)
	if err := cfg.validate(); err != nil {
		return err
	}
	p.setConfiguration(cfg)
	return nil
}
