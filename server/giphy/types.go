package giphy

import (
	"context"
	"errors"
)

var (
	ErrNotConfigured = errors.New("giphy api key not configured")
	ErrRateLimited   = errors.New("giphy rate limit exceeded")
	ErrUpstream      = errors.New("giphy request failed")
)

type Gif struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	PreviewURL string `json:"previewUrl"`
	PostURL    string `json:"postUrl"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
}

// Page counts provider rows before filtering incomplete renditions.
// NextOffset is zero when there is no next page.
type Page struct {
	Items      []Gif
	NextOffset int
}

type Client interface {
	Search(ctx context.Context, query string, offset, limit int) (Page, error)
	Trending(ctx context.Context, offset, limit int) (Page, error)
}
