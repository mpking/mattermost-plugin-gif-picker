package giphy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultBaseURL  = "https://api.giphy.com/v1/gifs"
	defaultLimit    = 24
	maxResponseSize = 10 << 20
)

type clientConfig struct {
	apiKey           string
	rating           string
	language         string
	previewRendition string
	postRendition    string
	baseURL          string
	httpClient       *http.Client
}

type httpClient struct {
	apiKey           string
	rating           string
	language         string
	previewRendition string
	postRendition    string
	baseURL          string
	httpClient       *http.Client
}

type giphyResponse struct {
	Data       []giphyItem `json:"data"`
	Pagination struct {
		Total *int `json:"total_count"`
	} `json:"pagination"`
	Meta struct {
		Status int `json:"status"`
	} `json:"meta"`
}

type giphyItem struct {
	ID     string                    `json:"id"`
	Title  string                    `json:"title"`
	Images map[string]giphyRendition `json:"images"`
}

type giphyRendition struct {
	URL    string `json:"url"`
	Width  string `json:"width"`
	Height string `json:"height"`
}

func NewClient(apiKey, rating, language, previewRendition, postRendition string) Client {
	return newClient(clientConfig{
		apiKey:           apiKey,
		rating:           rating,
		language:         language,
		previewRendition: previewRendition,
		postRendition:    postRendition,
	})
}

func newClient(cfg clientConfig) Client {
	if cfg.baseURL == "" {
		cfg.baseURL = defaultBaseURL
	}
	cfg.baseURL = strings.TrimRight(cfg.baseURL, "/")
	if cfg.httpClient == nil {
		cfg.httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	if cfg.previewRendition == "" {
		cfg.previewRendition = "fixed_width_small"
	}
	if cfg.postRendition == "" {
		cfg.postRendition = "downsized_large"
	}
	return &httpClient{
		apiKey:           cfg.apiKey,
		rating:           cfg.rating,
		language:         cfg.language,
		previewRendition: cfg.previewRendition,
		postRendition:    cfg.postRendition,
		baseURL:          cfg.baseURL,
		httpClient:       cfg.httpClient,
	}
}

func (c *httpClient) Search(ctx context.Context, query string, offset, limit int) (Page, error) {
	return c.fetch(ctx, "/search", query, offset, limit)
}

func (c *httpClient) Trending(ctx context.Context, offset, limit int) (Page, error) {
	return c.fetch(ctx, "/trending", "", offset, limit)
}

func (c *httpClient) fetch(ctx context.Context, endpoint, query string, offset, limit int) (Page, error) {
	if c.apiKey == "" {
		return Page{}, ErrNotConfigured
	}
	values := url.Values{}
	if endpoint == "/search" {
		values.Set("q", query)
	}
	if limit <= 0 {
		limit = defaultLimit
	}
	if offset < 0 {
		offset = 0
	}
	values.Set("limit", strconv.Itoa(limit))
	values.Set("offset", strconv.Itoa(offset))
	if c.rating != "" && c.rating != "none" {
		values.Set("rating", c.rating)
	}
	if c.language != "" {
		values.Set("lang", c.language)
	}
	values.Set("api_key", c.apiKey)
	requestURL := c.baseURL + endpoint + "?" + values.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return Page{}, fmt.Errorf("%w: failed to build request", ErrUpstream)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return Page{}, fmt.Errorf("%w: request failed", ErrUpstream)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests {
		return Page{}, ErrRateLimited
	}
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return Page{}, fmt.Errorf("%w: unexpected status %d", ErrUpstream, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize))
	if err != nil {
		return Page{}, fmt.Errorf("%w: failed to read response", ErrUpstream)
	}

	var payload giphyResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return Page{}, fmt.Errorf("%w: invalid response", ErrUpstream)
	}
	if payload.Meta.Status == http.StatusTooManyRequests {
		return Page{}, ErrRateLimited
	}
	if payload.Meta.Status != 0 && payload.Meta.Status != http.StatusOK {
		return Page{}, fmt.Errorf("%w: upstream status %d", ErrUpstream, payload.Meta.Status)
	}

	gifs := make([]Gif, 0, len(payload.Data))
	for _, item := range payload.Data {
		gif, ok := c.mapItem(item)
		if !ok {
			continue
		}
		gifs = append(gifs, gif)
	}
	// Advance by the number returned, even when some rows lack a rendition.
	count := len(payload.Data)
	page := Page{Items: gifs}
	total := payload.Pagination.Total
	if count > 0 && ((total == nil && count >= limit) || (total != nil && offset+count < *total)) {
		page.NextOffset = offset + count
	}
	return page, nil
}

func (c *httpClient) mapItem(item giphyItem) (Gif, bool) {
	preview := item.Images[c.previewRendition]
	post := item.Images[c.postRendition]

	previewURL := strings.TrimSpace(preview.URL)
	postURL := strings.TrimSpace(post.URL)
	if previewURL == "" || postURL == "" {
		return Gif{}, false
	}

	width := parseDimension(item.Images["original"].Width)
	if width == 0 {
		width = parseDimension(preview.Width)
	}
	height := parseDimension(item.Images["original"].Height)
	if height == 0 {
		height = parseDimension(preview.Height)
	}

	return Gif{
		ID:         item.ID,
		Title:      sanitizeTitle(item.Title),
		PreviewURL: previewURL,
		PostURL:    postURL,
		Width:      width,
		Height:     height,
	}, true
}

func parseDimension(raw string) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return 0
	}
	return value
}

var titleReplacer = strings.NewReplacer("[", "", "]", "", "\r\n", " ", "\n", " ", "\r", " ")

func sanitizeTitle(raw string) string {
	title := strings.Join(strings.Fields(titleReplacer.Replace(raw)), " ")
	if title == "" {
		return "GIF"
	}
	return title
}
