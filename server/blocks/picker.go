package blocks

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/mattermost/mattermost/server/public/model"

	"github.com/mpking/mattermost-plugin-gif-picker/server/giphy"
)

const (
	PluginID           = "mattermost-gif-picker"
	ActionURL          = "/plugins/" + PluginID + "/api/action"
	AttributionLogoURL = "/plugins/" + PluginID + "/public/powered-by-giphy.png"
	AttributionURL     = "https://giphy.com"
	PageSize           = 12
	Columns            = 3
	MaxRows            = 4
	MaxTotalBlocks     = 100
	MaxActions         = 50
	ActionSendPrefix   = "send_"
	ActionNext         = "next"
	ActionPrev         = "prev"
	TileImageSize      = "small"
	TileImageMaxWidth  = 160
	TileImageMaxHeight = 160
)

type Item struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	PreviewURL string `json:"previewUrl"`
	PostURL    string `json:"postUrl"`
}

type PickerPayload struct {
	Blocks  []any
	Actions map[string]any
}

func (p PickerPayload) Props() model.StringInterface {
	props := model.StringInterface{
		model.PostPropsMmBlocks: p.Blocks,
	}
	if len(p.Actions) > 0 {
		props[model.PostPropsMmBlocksActions] = p.Actions
	}
	return props
}

func ItemFromGif(g giphy.Gif) (Item, bool) {
	if ValidateGiphyMediaURL(g.PreviewURL) != nil || ValidateGiphyMediaURL(g.PostURL) != nil {
		return Item{}, false
	}
	id := strings.TrimSpace(g.ID)
	if len(id) > 128 {
		id = id[:128]
	}
	return Item{
		ID:         id,
		Title:      SanitizeTitle(g.Title),
		PreviewURL: g.PreviewURL,
		PostURL:    g.PostURL,
	}, true
}

func BuildPicker(query string, offset int, rootID string, page giphy.Page, history []int) PickerPayload {
	query = NormalizeQuery(query)
	if offset < 0 {
		offset = 0
	}

	validItems := make([]Item, 0, PageSize)
	for _, gif := range page.Items {
		if len(validItems) >= PageSize {
			break
		}
		item, ok := ItemFromGif(gif)
		if !ok {
			continue
		}
		validItems = append(validItems, item)
	}

	actions := make(map[string]any)
	blocks := make([]any, 0, 1+len(validItems)*3+4)
	blocks = append(blocks, map[string]any{
		"type": "text",
		"text": headerText(query),
	})

	if len(validItems) == 0 {
		emptyText := "No GIFs found. Try another search with `/gif <query>`."
		if page.NextOffset > offset && page.NextOffset <= MaxOffset {
			emptyText = "No usable GIFs on this page. Try Next."
		} else if query == "" {
			emptyText = "No trending GIFs found. Try `/gif <query>`."
		}
		blocks = append(blocks, map[string]any{
			"type":      "text",
			"text":      emptyText,
			"is_subtle": true,
			"size":      "small",
		})
	}

	for rowStart := 0; rowStart < len(validItems); rowStart += Columns {
		rowEnd := rowStart + Columns
		if rowEnd > len(validItems) {
			rowEnd = len(validItems)
		}

		columns := make([]any, 0, rowEnd-rowStart)
		for i := rowStart; i < rowEnd; i++ {
			item := validItems[i]
			actionID := ActionSendPrefix + strconv.Itoa(i)
			columns = append(columns, map[string]any{
				"type":  "column",
				"width": "stretch",
				"items": []any{
					map[string]any{
						"type":                 "image",
						"url":                  item.PreviewURL,
						"alt_text":             item.Title,
						"title":                item.Title,
						"size":                 TileImageSize,
						"max_width":            TileImageMaxWidth,
						"max_height":           TileImageMaxHeight,
						"horizontal_alignment": "center",
					},
					map[string]any{
						"type":      "button",
						"text":      "Send",
						"action_id": actionID,
					},
				},
			})
			actions[actionID] = externalAction(map[string]any{
				"action":  actionID,
				"query":   query,
				"offset":  offset,
				"root_id": rootID,
				"item": map[string]any{
					"title":   item.Title,
					"postUrl": item.PostURL,
				},
			})
		}

		blocks = append(blocks, map[string]any{
			"type":    "column_set",
			"gap":     "small",
			"columns": columns,
		})
	}

	navButtons := make([]any, 0, 2)
	if offset > 0 {
		navButtons = append(navButtons, map[string]any{
			"type":      "button",
			"text":      "Previous",
			"action_id": ActionPrev,
		})
		ctx := pageContext(ActionPrev, query, offset, rootID)
		if len(history) > 0 {
			ctx["history"] = history
		}
		actions[ActionPrev] = externalAction(ctx)
	}
	if page.NextOffset > offset && page.NextOffset <= MaxOffset {
		navButtons = append(navButtons, map[string]any{
			"type":      "button",
			"text":      "Next",
			"action_id": ActionNext,
		})
		ctx := pageContext(ActionNext, query, offset, rootID)
		ctx["next_offset"] = page.NextOffset
		if len(history) > 0 {
			ctx["history"] = history
		}
		actions[ActionNext] = externalAction(ctx)
	}
	if len(navButtons) > 0 {
		blocks = append(blocks, map[string]any{
			"type":    "container",
			"flow":    "horizontal",
			"gap":     "small",
			"content": navButtons,
		})
	}

	blocks = append(blocks, map[string]any{
		"type":      "text",
		"text":      "Run `/gif <query>` to search for something else.",
		"is_subtle": true,
		"size":      "small",
	})

	return PickerPayload{Blocks: blocks, Actions: actions}
}

func headerText(query string) string {
	title := "**Trending GIFs**"
	if query != "" {
		safeQuery := strings.NewReplacer("`", "'", "\n", " ", "\r", " ").Replace(query)
		if utf8.RuneCountInString(safeQuery) > 80 {
			safeQuery = string([]rune(safeQuery)[:80])
		}
		title = fmt.Sprintf("**GIFs** for `%s`", safeQuery)
	}
	return fmt.Sprintf("%s · Powered by [GIPHY](%s) ![Powered by GIPHY](%s)", title, AttributionURL, AttributionLogoURL)
}

func pageContext(action, query string, offset int, rootID string) map[string]any {
	return map[string]any{
		"action":  action,
		"query":   query,
		"offset":  offset,
		"root_id": rootID,
	}
}

func externalAction(context map[string]any) map[string]any {
	return map[string]any{
		"type":    model.MmBlocksActionTypeExternal,
		"url":     ActionURL,
		"context": context,
	}
}

func CountBlocks(blocks []any) int {
	total := 0
	for _, raw := range blocks {
		block, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		total++
		switch block["type"] {
		case "container":
			total += CountBlocks(asAnySlice(block["content"]))
		case "collapsible":
			total += CountBlocks(asAnySlice(block["header"]))
			total += CountBlocks(asAnySlice(block["content"]))
		case "column_set":
			total += CountBlocks(asAnySlice(block["columns"]))
		case "column":
			total += CountBlocks(asAnySlice(block["items"]))
		}
	}
	return total
}

func asAnySlice(raw any) []any {
	items, _ := raw.([]any)
	return items
}
