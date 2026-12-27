package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"

	"github.com/mpking/mattermost-plugin-gif-picker/server/blocks"
)

const maxActionBodyBytes = 1 << 20

type actionRequest struct {
	model.PostActionIntegrationRequest
	RootId string `json:"root_id"`
}

type actionResponse struct {
	Update           *model.Post `json:"update,omitempty"`
	EphemeralText    string      `json:"ephemeral_text,omitempty"`
	Error            string      `json:"error,omitempty"`
	SkipSlackParsing bool        `json:"skip_slack_parsing,omitempty"`
}

type actionContext struct {
	action     string
	query      string
	offset     int
	nextOffset int
	history    []int
	rootID     string
	item       *blocks.Item
}

func (p *Plugin) handleAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSON(w, http.StatusMethodNotAllowed, actionResponse{Error: "method not allowed"})
		return
	}

	headerUserID := strings.TrimSpace(r.Header.Get("Mattermost-User-Id"))
	if headerUserID == "" {
		writeJSON(w, http.StatusUnauthorized, actionResponse{Error: "unauthorized"})
		return
	}

	var req actionRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxActionBodyBytes)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, actionResponse{Error: "invalid request body"})
		return
	}

	if req.UserId == "" {
		writeJSON(w, http.StatusBadRequest, actionResponse{Error: "user_id is required"})
		return
	}
	if req.UserId != headerUserID {
		writeJSON(w, http.StatusUnauthorized, actionResponse{Error: "user mismatch"})
		return
	}
	if strings.TrimSpace(req.ChannelId) == "" {
		writeJSON(w, http.StatusBadRequest, actionResponse{Error: "channel_id is required"})
		return
	}
	if p.API == nil {
		writeJSON(w, http.StatusInternalServerError, actionResponse{Error: "plugin unavailable"})
		return
	}
	if !p.API.HasPermissionToChannel(req.UserId, req.ChannelId, model.PermissionReadChannel) ||
		!p.API.HasPermissionToChannel(req.UserId, req.ChannelId, model.PermissionCreatePost) {
		writeJSON(w, http.StatusForbidden, actionResponse{Error: "You do not have permission to post in this channel."})
		return
	}

	ctx, err := parseActionContext(req.Context)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, actionResponse{Error: "invalid action context"})
		return
	}

	switch {
	case strings.HasPrefix(ctx.action, blocks.ActionSendPrefix):
		p.handleSendAction(w, &req, ctx)
	case ctx.action == blocks.ActionNext:
		p.handlePageAction(w, r, &req, ctx, 1)
	case ctx.action == blocks.ActionPrev:
		p.handlePageAction(w, r, &req, ctx, -1)
	default:
		writeJSON(w, http.StatusBadRequest, actionResponse{Error: "unknown action"})
	}
}

func (p *Plugin) handleSendAction(w http.ResponseWriter, req *actionRequest, ctx *actionContext) {
	if ctx.item == nil {
		writeJSON(w, http.StatusBadRequest, actionResponse{Error: "invalid GIF selection"})
		return
	}

	rootID := ctx.rootID
	if rootID == "" {
		rootID = strings.TrimSpace(req.RootId)
	}
	if err := validateRootID(rootID); err != nil {
		writeJSON(w, http.StatusBadRequest, actionResponse{Error: "invalid root_id"})
		return
	}

	if strings.TrimSpace(req.PostId) == "" {
		writeJSON(w, http.StatusBadRequest, actionResponse{Error: "post_id is required"})
		return
	}

	// One selection per ephemeral picker, including callbacks on other nodes.
	// Keep only a short-lived marker, never the GIF or search terms.
	key := "send:" + req.UserId + ":" + req.PostId
	claim := []byte(model.NewId())
	written, appErr := p.API.KVSetWithOptions(key, claim, model.PluginKVSetOptions{
		Atomic: true, ExpireInSeconds: 300,
	})
	if appErr != nil {
		writeJSON(w, http.StatusOK, actionResponse{Error: "Could not send the GIF. Please try again."})
		return
	}
	if !written {
		writeJSON(w, http.StatusOK, actionResponse{})
		return
	}

	post := &model.Post{
		UserId:    req.UserId,
		ChannelId: req.ChannelId,
		RootId:    rootID,
		Message:   fmt.Sprintf("![%s](%s)", ctx.item.Title, ctx.item.PostURL),
	}
	if _, appErr := p.API.CreatePost(post); appErr != nil {
		if _, err := p.API.KVCompareAndDelete(key, claim); err != nil {
			p.API.LogWarn("Could not release GIF send marker", "error", err.Error())
		}
		writeJSON(w, http.StatusOK, actionResponse{Error: "Could not send the GIF. Please try again."})
		return
	}

	p.API.DeleteEphemeralPost(req.UserId, req.PostId)
	writeJSON(w, http.StatusOK, actionResponse{})
}

func (p *Plugin) handlePageAction(w http.ResponseWriter, r *http.Request, req *actionRequest, ctx *actionContext, direction int) {
	newOffset := ctx.nextOffset
	history := ctx.history
	// Only carry page boundaries after a short, non-final provider page.
	if direction < 0 {
		newOffset = ctx.offset - blocks.PageSize
		if n := len(history); n > 0 {
			newOffset, history = history[n-1], history[:n-1]
		}
	} else if len(history) > 0 || newOffset != ctx.offset+blocks.PageSize {
		history = append(history, ctx.offset)
	}
	if direction < 0 && newOffset < 0 {
		writeJSON(w, http.StatusOK, actionResponse{EphemeralText: "You are already on the first page."})
		return
	}
	if newOffset > blocks.MaxOffset {
		writeJSON(w, http.StatusOK, actionResponse{EphemeralText: "No more GIFs found. Try a different search with `/gif <query>`."})
		return
	}
	client := p.giphyClient()
	if client == nil {
		writeJSON(w, http.StatusOK, actionResponse{Error: msgNotConfigured})
		return
	}

	page, err := fetchGifs(r.Context(), client, ctx.query, newOffset)
	if err != nil {
		writeJSON(w, http.StatusOK, actionResponse{EphemeralText: giphyErrorMessage(err)})
		return
	}
	if direction > 0 && len(page.Items) == 0 && page.NextOffset == 0 {
		writeJSON(w, http.StatusOK, actionResponse{EphemeralText: "No more GIFs found. Try a different search with `/gif <query>`."})
		return
	}

	rootID := ctx.rootID
	if rootID == "" {
		rootID = strings.TrimSpace(req.RootId)
	}
	if err := validateRootID(rootID); err != nil {
		writeJSON(w, http.StatusBadRequest, actionResponse{Error: "invalid root_id"})
		return
	}

	payload := blocks.BuildPicker(ctx.query, newOffset, rootID, page, history)
	now := model.GetMillis()
	updatedPost := &model.Post{
		Id:        req.PostId,
		UserId:    p.ephemeralAuthorID(req.UserId),
		ChannelId: req.ChannelId,
		RootId:    rootID,
		Message:   "GIF picker",
		Props:     payload.Props(),
		CreateAt:  now,
		UpdateAt:  now,
	}
	p.API.UpdateEphemeralPost(req.UserId, updatedPost)
	writeJSON(w, http.StatusOK, actionResponse{})
}

func parseActionContext(raw map[string]any) (*actionContext, error) {
	if raw == nil {
		return nil, errors.New("missing action context")
	}

	action, ok := asString(raw["action"])
	if !ok || action == "" || len(action) > 64 {
		return nil, errors.New("invalid action")
	}

	sendIndex := -1
	switch {
	case action == blocks.ActionNext || action == blocks.ActionPrev:
	case strings.HasPrefix(action, blocks.ActionSendPrefix):
		suffix := strings.TrimPrefix(action, blocks.ActionSendPrefix)
		if suffix == "" || len(suffix) > 2 {
			return nil, errors.New("invalid send action")
		}
		n, err := strconv.Atoi(suffix)
		if err != nil || n < 0 || n >= blocks.PageSize || strconv.Itoa(n) != suffix {
			return nil, errors.New("invalid send action")
		}
		sendIndex = n
	default:
		return nil, errors.New("unknown action")
	}

	queryValue, exists := raw["query"]
	if !exists {
		return nil, errors.New("missing query")
	}
	query, ok := asString(queryValue)
	if !ok {
		return nil, errors.New("invalid query")
	}
	query = blocks.NormalizeQuery(query)
	if err := blocks.ValidateQuery(query); err != nil {
		return nil, err
	}

	offsetValue, exists := raw["offset"]
	if !exists {
		return nil, errors.New("missing offset")
	}
	offset, ok := asInt(offsetValue)
	if !ok || offset < 0 || offset > blocks.MaxOffset {
		return nil, errors.New("invalid offset")
	}

	nextOffset := offset + blocks.PageSize // Also support pickers opened before upgrade.
	if value, exists := raw["next_offset"]; exists {
		nextOffset, ok = asInt(value)
		if !ok || nextOffset <= offset || nextOffset > offset+blocks.PageSize {
			return nil, errors.New("invalid next offset")
		}
	}

	var history []int
	if value, exists := raw["history"]; exists {
		entries, ok := value.([]any)
		if !ok || len(entries) > offset {
			return nil, errors.New("invalid page history")
		}
		for _, entry := range entries {
			prev, ok := asInt(entry)
			if !ok || prev < 0 || prev >= offset || (len(history) > 0 && prev <= history[len(history)-1]) {
				return nil, errors.New("invalid previous offset")
			}
			history = append(history, prev)
		}
	}

	rootID := ""
	if rootValue, exists := raw["root_id"]; exists && rootValue != nil {
		root, ok := asString(rootValue)
		if !ok {
			return nil, errors.New("invalid root_id")
		}
		if err := validateRootID(root); err != nil {
			return nil, err
		}
		rootID = root
	}

	var item *blocks.Item
	if sendIndex >= 0 {
		itemValue, exists := raw["item"]
		if !exists {
			return nil, errors.New("missing item")
		}
		itemMap, ok := asStringAnyMap(itemValue)
		if !ok {
			return nil, errors.New("invalid item")
		}
		parsed, err := parseContextItem(itemMap)
		if err != nil {
			return nil, err
		}
		item = &parsed
	}

	return &actionContext{
		action:     action,
		query:      query,
		offset:     offset,
		nextOffset: nextOffset,
		history:    history,
		rootID:     rootID,
		item:       item,
	}, nil
}

func parseContextItem(raw map[string]any) (blocks.Item, error) {
	var item blocks.Item
	if idValue, exists := raw["id"]; exists {
		id, ok := asString(idValue)
		if !ok || len(id) > 128 || strings.ContainsAny(id, "\r\n\x00") {
			return item, errors.New("invalid item id")
		}
		item.ID = id
	}

	title := ""
	if titleValue, exists := raw["title"]; exists {
		value, ok := asString(titleValue)
		if !ok || len(value) > 4096 {
			return item, errors.New("invalid item title")
		}
		title = value
	}
	item.Title = blocks.SanitizeTitle(title)

	postValue, exists := raw["postUrl"]
	if !exists {
		return item, errors.New("missing post url")
	}
	postURL, ok := asString(postValue)
	if !ok {
		return item, errors.New("invalid post url")
	}
	if err := blocks.ValidateGiphyMediaURL(postURL); err != nil {
		return item, err
	}
	item.PostURL = postURL

	if previewValue, exists := raw["previewUrl"]; exists && previewValue != nil {
		previewURL, ok := asString(previewValue)
		if !ok {
			return item, errors.New("invalid preview url")
		}
		if previewURL != "" {
			if err := blocks.ValidateGiphyMediaURL(previewURL); err != nil {
				return item, err
			}
			item.PreviewURL = previewURL
		}
	}

	return item, nil
}

func validateRootID(rootID string) error {
	if rootID == "" {
		return nil
	}
	if len(rootID) > 64 {
		return errors.New("root_id too long")
	}
	for _, r := range rootID {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return errors.New("invalid root_id")
	}
	return nil
}

func asString(value any) (string, bool) {
	s, ok := value.(string)
	return s, ok
}

func asStringAnyMap(value any) (map[string]any, bool) {
	switch v := value.(type) {
	case map[string]any:
		return v, true
	case map[string]string:
		converted := make(map[string]any, len(v))
		for key, item := range v {
			converted[key] = item
		}
		return converted, true
	default:
		return nil, false
	}
}

func asInt(value any) (int, bool) {
	switch v := value.(type) {
	case int:
		return v, true
	case int8:
		return int(v), true
	case int16:
		return int(v), true
	case int32:
		return int(v), true
	case int64:
		if v < -1_000_000_000 || v > 1_000_000_000 {
			return 0, false
		}
		return int(v), true
	case float32:
		return floatToInt(float64(v))
	case float64:
		return floatToInt(v)
	case json.Number:
		n, err := v.Int64()
		if err != nil || n < -1_000_000_000 || n > 1_000_000_000 {
			return 0, false
		}
		return int(n), true
	case string:
		n, err := strconv.Atoi(v)
		if err != nil {
			return 0, false
		}
		return n, true
	default:
		return 0, false
	}
}

func floatToInt(v float64) (int, bool) {
	if math.IsNaN(v) || math.IsInf(v, 0) || math.Trunc(v) != v {
		return 0, false
	}
	if v < -1_000_000_000 || v > 1_000_000_000 {
		return 0, false
	}
	return int(v), true
}
