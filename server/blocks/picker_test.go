package blocks

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mpking/mattermost-plugin-gif-picker/server/giphy"
)

func testGifs(n int) []giphy.Gif {
	gifs := make([]giphy.Gif, 0, n)
	for i := 0; i < n; i++ {
		gifs = append(gifs, giphy.Gif{
			ID:         fmt.Sprintf("gif%d", i),
			Title:      fmt.Sprintf("GIF %d", i),
			PreviewURL: fmt.Sprintf("https://media.giphy.com/media/%d/200w.gif", i),
			PostURL:    fmt.Sprintf("https://media.giphy.com/media/%d/giphy.gif", i),
			Width:      200,
			Height:     150,
		})
	}
	return gifs
}

func payloadActionIDs(t *testing.T, payload PickerPayload) map[string]struct{} {
	t.Helper()
	ids := make(map[string]struct{}, len(payload.Actions))
	for id := range payload.Actions {
		ids[id] = struct{}{}
	}
	return ids
}

func TestBuildPickerPageAndLimits(t *testing.T) {
	gifs := testGifs(PageSize)
	for i := range gifs {
		gifs[i].Title = fmt.Sprintf("Title [%d]\nline", i)
	}

	payload := BuildPicker("cats", 0, "root-id", giphy.Page{Items: gifs, NextOffset: PageSize}, nil)

	require.LessOrEqual(t, CountBlocks(payload.Blocks), MaxTotalBlocks)
	require.LessOrEqual(t, len(payload.Actions), MaxActions)
	require.Len(t, payload.Actions, PageSize+1)

	referenced := model.CollectMmBlockActionIDs(payload.Blocks)
	assert.Equal(t, payloadActionIDs(t, payload), referenced)

	props := payload.Props()
	require.NoError(t, model.ValidateMmBlocksActions(&model.Post{Props: props}))

	idPattern := regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	for id := range payload.Actions {
		assert.Regexp(t, idPattern, id)
	}

	var rows, images, sendButtons int
	var header string
	for _, raw := range payload.Blocks {
		block := raw.(map[string]any)
		switch block["type"] {
		case "text":
			if text, _ := block["text"].(string); strings.Contains(text, "Powered by GIPHY") {
				header = text
			}
		case "image":
			images++
		case "column_set":
			rows++
			columns := block["columns"].([]any)
			assert.LessOrEqual(t, len(columns), Columns)
			for _, rawColumn := range columns {
				column := rawColumn.(map[string]any)
				items := column["items"].([]any)
				require.Len(t, items, 2)
				image := items[0].(map[string]any)
				button := items[1].(map[string]any)
				assert.Equal(t, "image", image["type"])
				images++
				assert.Equal(t, "button", button["type"])
				assert.Equal(t, "Send", button["text"])
				assert.NotContains(t, image["alt_text"], "[")
				assert.NotContains(t, image["alt_text"], "]")
				assert.NotContains(t, image["alt_text"], "\n")
				assert.Equal(t, "small", image["size"])
				if id, _ := button["action_id"].(string); strings.HasPrefix(id, ActionSendPrefix) {
					sendButtons++
				}
			}
		}
	}

	assert.Equal(t, 4, rows)
	assert.Equal(t, 12, images)
	assert.Equal(t, 12, sendButtons)
	assert.Contains(t, header, "cats")
	assert.Contains(t, header, "Powered by GIPHY")
	assert.Contains(t, header, AttributionLogoURL)

	assert.Contains(t, payload.Actions, ActionNext)
	assert.NotContains(t, payload.Actions, ActionPrev)
	assert.NotContains(t, payload.Actions, "send_12")

	send0 := payload.Actions["send_0"].(map[string]any)
	assert.Equal(t, model.MmBlocksActionTypeExternal, send0["type"])
	assert.Equal(t, ActionURL, send0["url"])
	sendCtx := send0["context"].(map[string]any)
	assert.Equal(t, "send_0", sendCtx["action"])
	assert.Equal(t, "cats", sendCtx["query"])
	assert.Equal(t, 0, sendCtx["offset"])
	assert.Equal(t, "root-id", sendCtx["root_id"])
	item := sendCtx["item"].(map[string]any)
	assert.Equal(t, gifs[0].PostURL, item["postUrl"])
	_, hasSecret := sendCtx["apiKey"]
	assert.False(t, hasSecret)
	_, hasKey := sendCtx["api_key"]
	assert.False(t, hasKey)
}

func TestBuildPickerTrimsToPageSize(t *testing.T) {
	payload := BuildPicker("many", 0, "root-id", giphy.Page{Items: testGifs(30), NextOffset: PageSize}, nil)
	require.LessOrEqual(t, CountBlocks(payload.Blocks), MaxTotalBlocks)
	require.LessOrEqual(t, len(payload.Actions), MaxActions)
	assert.Len(t, payload.Actions, PageSize+1)
	assert.Contains(t, payload.Actions, "send_11")
	assert.NotContains(t, payload.Actions, "send_12")
	require.NoError(t, model.ValidateMmBlocksActions(&model.Post{Props: payload.Props()}))
}

func TestBuildPickerPaginationControls(t *testing.T) {
	t.Run("middle page has prev and next", func(t *testing.T) {
		payload := BuildPicker("dogs", 12, "root-1", giphy.Page{Items: testGifs(PageSize), NextOffset: 2 * PageSize}, nil)
		assert.Contains(t, payload.Actions, ActionPrev)
		assert.Contains(t, payload.Actions, ActionNext)
		assert.Len(t, payload.Actions, PageSize+2)

		prevCtx := payload.Actions[ActionPrev].(map[string]any)["context"].(map[string]any)
		nextCtx := payload.Actions[ActionNext].(map[string]any)["context"].(map[string]any)
		assert.Equal(t, 12, prevCtx["offset"])
		assert.Equal(t, 12, nextCtx["offset"])
		assert.Equal(t, "root-1", prevCtx["root_id"])
		assert.Equal(t, "root-1", nextCtx["root_id"])
		require.NoError(t, model.ValidateMmBlocksActions(&model.Post{Props: payload.Props()}))
	})

	t.Run("short page has prev but no next", func(t *testing.T) {
		payload := BuildPicker("dogs", 12, "root-1", giphy.Page{Items: testGifs(2)}, nil)
		assert.Contains(t, payload.Actions, ActionPrev)
		assert.NotContains(t, payload.Actions, ActionNext)
		assert.Contains(t, payload.Actions, "send_0")
		assert.Contains(t, payload.Actions, "send_1")
		assert.NotContains(t, payload.Actions, "send_2")
		assert.Len(t, payload.Actions, 3)
		require.NoError(t, model.ValidateMmBlocksActions(&model.Post{Props: payload.Props()}))
	})
}

func TestBuildPickerPropsJSONRoundTrip(t *testing.T) {
	payload := BuildPicker("cats", 0, "root-id", giphy.Page{Items: testGifs(PageSize), NextOffset: PageSize}, nil)
	encoded, err := json.Marshal(payload.Props())
	require.NoError(t, err)

	var decoded map[string]any
	require.NoError(t, json.Unmarshal(encoded, &decoded))
	require.NoError(t, model.ValidateMmBlocksActions(&model.Post{Props: model.StringInterface(decoded)}))

	actions := decoded[model.PostPropsMmBlocksActions].(map[string]any)
	ctx := actions["send_0"].(map[string]any)["context"].(map[string]any)
	assert.Equal(t, float64(0), ctx["offset"])
}

func TestBuildPickerFiltersUnsafeItems(t *testing.T) {
	gifs := []giphy.Gif{
		{ID: "bad1", Title: "Bad 1", PreviewURL: "https://evil.example/1.gif", PostURL: "https://media.giphy.com/media/1/giphy.gif"},
		{ID: "ok1", Title: "OK 1", PreviewURL: "https://media.giphy.com/media/1/200w.gif", PostURL: "https://media.giphy.com/media/1/giphy.gif"},
		{ID: "bad2", Title: "Bad 2", PreviewURL: "https://media.giphy.com/media/2/200w.gif", PostURL: "http://media.giphy.com/media/2/giphy.gif"},
		{ID: "ok2", Title: "OK 2", PreviewURL: "https://media2.giphy.com/media/2/200w.gif", PostURL: "https://media2.giphy.com/media/2/giphy.gif"},
	}
	payload := BuildPicker("cats", 0, "", giphy.Page{Items: gifs}, nil)
	assert.Contains(t, payload.Actions, "send_0")
	assert.Contains(t, payload.Actions, "send_1")
	assert.NotContains(t, payload.Actions, "send_2")
	assert.Len(t, payload.Actions, 2)
	require.NoError(t, model.ValidateMmBlocksActions(&model.Post{Props: payload.Props()}))
}

func TestBuildPickerEmptyState(t *testing.T) {
	payload := BuildPicker("", 0, "", giphy.Page{Items: nil}, nil)
	assert.NotContains(t, payload.Props(), model.PostPropsMmBlocksActions)
	require.NoError(t, model.ValidateMmBlocksActions(&model.Post{Props: payload.Props()}))
	assert.Empty(t, payload.Actions)

	var foundEmpty bool
	for _, raw := range payload.Blocks {
		block := raw.(map[string]any)
		if text, _ := block["text"].(string); strings.Contains(text, "No trending GIFs found") {
			foundEmpty = true
		}
	}
	assert.True(t, foundEmpty)
}

func TestSanitizeTitle(t *testing.T) {
	assert.Equal(t, "a(b) line", SanitizeTitle(" a[b]\nline "))
	assert.Equal(t, "GIF", SanitizeTitle(""))
	assert.Equal(t, "GIF", SanitizeTitle("  \n\t "))
	long := SanitizeTitle(strings.Repeat("a", MaxTitleLength+20))
	assert.Len(t, []rune(long), MaxTitleLength)
}

func TestNormalizeQuery(t *testing.T) {
	assert.Equal(t, "happy cats", NormalizeQuery(`  "happy cats"  `))
	assert.Equal(t, "happy cats", NormalizeQuery(`'happy cats'`))
	assert.Equal(t, "happy cats", NormalizeQuery("happy   cats"))
	assert.Equal(t, "", NormalizeQuery(`""`))
}

func TestValidateGiphyMediaURL(t *testing.T) {
	valid := []string{
		"https://media.giphy.com/media/abc/giphy.gif",
		"https://media0.giphy.com/media/abc/200w.gif",
		"https://media4.giphy.com/media/abc/giphy.gif",
		"https://i.giphy.com/media/abc/giphy.gif",
	}
	for _, raw := range valid {
		assert.NoError(t, ValidateGiphyMediaURL(raw), raw)
	}

	invalid := []string{
		"",
		"http://media.giphy.com/media/abc/giphy.gif",
		"https://evil.example/media/abc/giphy.gif",
		"https://media.giphy.com.evil.example/media/abc/giphy.gif",
		"https://media.giphy.com@evil.example/media/abc/giphy.gif",
		"https://giphy.com/media/abc/giphy.gif",
		"https://media.giphy.com:8443/media/abc/giphy.gif",
		"https://media.giphy.com/",
		"javascript:alert(1)",
	}
	for _, raw := range invalid {
		assert.Error(t, ValidateGiphyMediaURL(raw), raw)
	}
}
