package blocks

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	MaxTitleLength = 200
	MaxQueryLength = 256
	MaxOffset      = 10000
)

var giphyMediaHostPattern = regexp.MustCompile(`^(media[0-9]*|i)\.giphy\.com$`)

func NormalizeQuery(raw string) string {
	query := strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
	if len(query) >= 2 {
		quote := query[0]
		if (quote == '"' || quote == '\'') && query[len(query)-1] == quote && strings.Count(query, string(quote)) == 2 {
			query = strings.TrimSpace(query[1 : len(query)-1])
		}
	}
	return query
}

func ValidateQuery(query string) error {
	if !utf8.ValidString(query) {
		return errors.New("invalid query")
	}
	if utf8.RuneCountInString(query) > MaxQueryLength {
		return errors.New("query too long")
	}
	for _, r := range query {
		if r < 0x20 || r == 0x7f {
			return errors.New("invalid query characters")
		}
	}
	return nil
}

func IsGiphyMediaHost(host string) bool {
	return giphyMediaHostPattern.MatchString(strings.ToLower(host))
}

func ValidateGiphyMediaURL(rawURL string) error {
	if rawURL == "" {
		return errors.New("empty media URL")
	}
	if len(rawURL) > 2048 {
		return errors.New("media URL too long")
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return errors.New("invalid media URL")
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return errors.New("media URL must use https")
	}
	if u.User != nil {
		return errors.New("media URL must not include user info")
	}
	if u.Host == "" {
		return errors.New("media URL missing host")
	}
	if port := u.Port(); port != "" && port != "443" {
		return errors.New("media URL has invalid port")
	}
	if !IsGiphyMediaHost(u.Hostname()) {
		return errors.New("media URL host is not allowed")
	}
	if u.Path == "" || u.Path == "/" {
		return errors.New("media URL missing path")
	}
	return nil
}

var titleReplacer = strings.NewReplacer(
	"\r\n", " ",
	"\n", " ",
	"\r", " ",
	"\t", " ",
	"[", "(",
	"]", ")",
	"\\", "/",
)

func SanitizeTitle(title string) string {
	title = strings.Join(strings.Fields(titleReplacer.Replace(title)), " ")
	if runes := []rune(title); len(runes) > MaxTitleLength {
		title = string(runes[:MaxTitleLength])
	}
	if title == "" {
		return "GIF"
	}
	return title
}
