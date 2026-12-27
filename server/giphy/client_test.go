package giphy

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestClient(baseURL string, apiKey, rating, language, preview, post string) Client {
	return newClient(clientConfig{
		apiKey:           apiKey,
		rating:           rating,
		language:         language,
		previewRendition: preview,
		postRendition:    post,
		baseURL:          baseURL,
		httpClient:       &http.Client{},
	})
}

func TestSearchSuccessAndMapping(t *testing.T) {
	var gotQuery map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search" {
			t.Errorf("path = %q, want /search", r.URL.Path)
		}
		gotQuery = map[string]string{}
		for key := range r.URL.Query() {
			gotQuery[key] = r.URL.Query().Get(key)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"meta": {"status": 200},
			"data": [
				{
					"id": "one",
					"title": " Hello [world]\nagain ",
					"images": {
						"fixed_width_small": {"url": "https://media/preview1.gif", "width": "100", "height": "80"},
						"downsized_large": {"url": "https://media/post1.gif"},
						"original": {"width": "480", "height": "320"}
					}
				},
				{
					"id": "two",
					"title": "",
					"images": {
						"fixed_width_small": {"url": "https://media/preview2.gif", "width": "200", "height": "150"},
						"downsized_large": {"url": "https://media/post2.gif"}
					}
				},
				{
					"id": "no-preview",
					"title": "missing preview",
					"images": {
						"fixed_width_small": {"url": ""},
						"downsized_large": {"url": "https://media/post3.gif"}
					}
				},
				{
					"id": "no-post",
					"title": "missing post",
					"images": {
						"fixed_width_small": {"url": "https://media/preview4.gif"},
						"downsized_large": {}
					}
				},
				{
					"id": "blank-preview",
					"title": "blank preview",
					"images": {
						"fixed_width_small": {"url": "   "},
						"downsized_large": {"url": "https://media/post5.gif"}
					}
				},
				{
					"id": "fallback-dims",
					"title": "fallback",
					"images": {
						"fixed_width_small": {"url": "https://media/preview6.gif", "width": "100", "height": "80"},
						"downsized_large": {"url": "https://media/post6.gif"},
						"original": {"width": "not-a-number", "height": "0"}
					}
				}
			]
		}`))
	}))
	defer server.Close()

	client := newTestClient(server.URL, "secret-key", "g", "en", "fixed_width_small", "downsized_large")
	page, err := client.Search(context.Background(), "cats", 10, 24)
	if err != nil {
		t.Fatalf("Search returned error: %v", err)
	}

	wantQuery := map[string]string{
		"api_key": "secret-key",
		"q":       "cats",
		"limit":   "24",
		"offset":  "10",
		"rating":  "g",
		"lang":    "en",
	}
	if len(gotQuery) != len(wantQuery) {
		t.Fatalf("query = %#v, want %#v", gotQuery, wantQuery)
	}
	for key, want := range wantQuery {
		if gotQuery[key] != want {
			t.Errorf("query[%q] = %q, want %q", key, gotQuery[key], want)
		}
	}

	gifs := page.Items
	if len(gifs) != 3 {
		t.Fatalf("got %d gifs, want 3: %#v", len(gifs), gifs)
	}

	want := []Gif{
		{ID: "one", Title: "Hello world again", PreviewURL: "https://media/preview1.gif", PostURL: "https://media/post1.gif", Width: 480, Height: 320},
		{ID: "two", Title: "GIF", PreviewURL: "https://media/preview2.gif", PostURL: "https://media/post2.gif", Width: 200, Height: 150},
		{ID: "fallback-dims", Title: "fallback", PreviewURL: "https://media/preview6.gif", PostURL: "https://media/post6.gif", Width: 100, Height: 80},
	}
	for i := range want {
		if gifs[i] != want[i] {
			t.Errorf("gifs[%d] = %#v, want %#v", i, gifs[i], want[i])
		}
	}
}

func TestTrendingAndQueryOptions(t *testing.T) {
	tests := []struct {
		name       string
		rating     string
		limit      int
		offset     int
		wantRating string
		wantLimit  string
		wantOffset string
	}{
		{name: "rating none omitted", rating: "none", limit: 5, offset: 3, wantRating: "", wantLimit: "5", wantOffset: "3"},
		{name: "rating empty omitted", rating: "", limit: 12, offset: 0, wantRating: "", wantLimit: "12", wantOffset: "0"},
		{name: "rating included", rating: "pg-13", limit: 1, offset: 2, wantRating: "pg-13", wantLimit: "1", wantOffset: "2"},
		{name: "defaults for invalid limit and offset", rating: "g", limit: 0, offset: -4, wantRating: "g", wantLimit: "24", wantOffset: "0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/trending" {
					t.Errorf("path = %q, want /trending", r.URL.Path)
				}
				q := r.URL.Query()
				if q.Has("q") {
					t.Errorf("unexpected q param: %q", q.Get("q"))
				}
				if got := q.Get("rating"); tt.wantRating == "" && q.Has("rating") || got != tt.wantRating {
					t.Errorf("rating = %q (present=%v), want %q", got, q.Has("rating"), tt.wantRating)
				}
				if got := q.Get("limit"); got != tt.wantLimit {
					t.Errorf("limit = %q, want %q", got, tt.wantLimit)
				}
				if got := q.Get("offset"); got != tt.wantOffset {
					t.Errorf("offset = %q, want %q", got, tt.wantOffset)
				}
				if got := q.Get("lang"); got != "fr" {
					t.Errorf("lang = %q, want fr", got)
				}
				if got := q.Get("api_key"); got != "key" {
					t.Errorf("api_key = %q, want key", got)
				}
				w.Write([]byte(`{"data":[{"id":"1","title":"Trending","images":{"fixed_width":{"url":"https://media/p.gif","width":"200","height":"100"},"downsized":{"url":"https://media/post.gif"}}}]}`))
			}))
			defer server.Close()

			client := newTestClient(server.URL, "key", tt.rating, "fr", "fixed_width", "downsized")
			page, err := client.Trending(context.Background(), tt.offset, tt.limit)
			if err != nil {
				t.Fatalf("Trending returned error: %v", err)
			}
			gifs := page.Items
			if len(gifs) != 1 || gifs[0].PreviewURL != "https://media/p.gif" || gifs[0].PostURL != "https://media/post.gif" {
				t.Fatalf("unexpected gifs: %#v", gifs)
			}
		})
	}
}

func TestClientErrors(t *testing.T) {
	t.Run("no key", func(t *testing.T) {
		called := false
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
			w.WriteHeader(http.StatusOK)
		}))
		defer server.Close()

		client := newTestClient(server.URL, "", "g", "en", "fixed_width_small", "downsized_large")
		if _, err := client.Search(context.Background(), "cats", 0, 24); !errors.Is(err, ErrNotConfigured) {
			t.Errorf("Search error = %v, want ErrNotConfigured", err)
		}
		if _, err := client.Trending(context.Background(), 0, 24); !errors.Is(err, ErrNotConfigured) {
			t.Errorf("Trending error = %v, want ErrNotConfigured", err)
		}
		if called {
			t.Error("request was made without an API key")
		}
	})

	t.Run("rate limited", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
			w.Write([]byte(`{"message":"slow down"}`))
		}))
		defer server.Close()

		client := newTestClient(server.URL, "key", "g", "en", "fixed_width_small", "downsized_large")
		if _, err := client.Search(context.Background(), "cats", 0, 24); !errors.Is(err, ErrRateLimited) {
			t.Errorf("Search error = %v, want ErrRateLimited", err)
		}
		if _, err := client.Trending(context.Background(), 0, 24); !errors.Is(err, ErrRateLimited) {
			t.Errorf("Trending error = %v, want ErrRateLimited", err)
		}
	})

	t.Run("upstream status", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer server.Close()

		client := newTestClient(server.URL, "secret-key", "g", "en", "fixed_width_small", "downsized_large")
		_, err := client.Search(context.Background(), "cats", 0, 24)
		if !errors.Is(err, ErrUpstream) {
			t.Errorf("Search error = %v, want ErrUpstream", err)
		}
		if err != nil && strings.Contains(err.Error(), "secret-key") {
			t.Errorf("error leaks API key: %v", err)
		}
	})

	t.Run("invalid json", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{not-json`))
		}))
		defer server.Close()

		client := newTestClient(server.URL, "key", "g", "en", "fixed_width_small", "downsized_large")
		if _, err := client.Trending(context.Background(), 0, 24); !errors.Is(err, ErrUpstream) {
			t.Errorf("Trending error = %v, want ErrUpstream", err)
		}
	})

	t.Run("network failure", func(t *testing.T) {
		client := newClient(clientConfig{
			apiKey:           "secret-key",
			baseURL:          "https://api.giphy.com/v1/gifs",
			previewRendition: "fixed_width_small",
			postRendition:    "downsized_large",
			httpClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return nil, errors.New("connection refused")
			})},
		})
		_, err := client.Search(context.Background(), "cats", 0, 24)
		if !errors.Is(err, ErrUpstream) {
			t.Errorf("Search error = %v, want ErrUpstream", err)
		}
		if err != nil && strings.Contains(err.Error(), "secret-key") {
			t.Errorf("error leaks API key: %v", err)
		}
	})
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestSanitizeTitle(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{in: "hello [world]", want: "hello world"},
		{in: "line1\nline2\r\nline3", want: "line1 line2 line3"},
		{in: "  spaced\tout  ", want: "spaced out"},
		{in: "", want: "GIF"},
		{in: "[]\n\r", want: "GIF"},
	}
	for _, tt := range tests {
		if got := sanitizeTitle(tt.in); got != tt.want {
			t.Errorf("sanitizeTitle(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestParseDimension(t *testing.T) {
	tests := []struct {
		in   string
		want int
	}{
		{in: "480", want: 480},
		{in: " 12 ", want: 12},
		{in: "", want: 0},
		{in: "abc", want: 0},
		{in: "0", want: 0},
		{in: "-5", want: 0},
	}
	for _, tt := range tests {
		if got := parseDimension(tt.in); got != tt.want {
			t.Errorf("parseDimension(%q) = %d, want %d", tt.in, got, tt.want)
		}
	}
}

func TestDefaultBaseURL(t *testing.T) {
	c := newClient(clientConfig{apiKey: "key", previewRendition: "fixed_width_small", postRendition: "downsized_large"})
	impl, ok := c.(*httpClient)
	if !ok {
		t.Fatalf("client type = %T, want *httpClient", c)
	}
	if impl.baseURL != defaultBaseURL {
		t.Errorf("baseURL = %q, want %q", impl.baseURL, defaultBaseURL)
	}
	if !strings.HasPrefix(impl.baseURL, "https://") {
		t.Errorf("default base URL should use https: %q", impl.baseURL)
	}
}

func TestNewClientEmptyKey(t *testing.T) {
	client := NewClient("", "g", "en", "fixed_width_small", "downsized_large")
	if client == nil {
		t.Fatal("NewClient returned nil")
	}
	if _, err := client.Search(context.Background(), "cats", 0, 24); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("Search error = %v, want ErrNotConfigured", err)
	}
}

func TestPaginationBeforeFiltering(t *testing.T) {
	for _, tc := range []struct {
		name               string
		count, total, want int
	}{
		{"missing rendition on full page", 12, 40, 24},
		{"exact final page", 12, 24, 0},
		{"short intermediate page", 3, 40, 15},
		{"empty response stops pagination", 0, 40, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				// All rows lack renditions.
				_ = json.NewEncoder(w).Encode(map[string]any{
					"data":       make([]struct{}, tc.count),
					"pagination": map[string]int{"total_count": tc.total, "offset": 12, "count": tc.count},
				})
			}))
			defer server.Close()
			page, err := newTestClient(server.URL, "key", "g", "en", "", "").Trending(t.Context(), 12, 12)
			if err != nil || len(page.Items) != 0 || page.NextOffset != tc.want {
				t.Fatalf("page = %#v, err = %v, want next offset %d", page, err, tc.want)
			}
		})
	}
}
