package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mpking/mattermost-plugin-gif-picker/server/blocks"
	"github.com/mpking/mattermost-plugin-gif-picker/server/giphy"
)

func newActionRequest(t *testing.T, body any, method, headerUser string) (*http.Request, *httptest.ResponseRecorder) {
	t.Helper()
	var payload []byte
	switch v := body.(type) {
	case string:
		payload = []byte(v)
	case []byte:
		payload = v
	default:
		var err error
		payload, err = json.Marshal(v)
		require.NoError(t, err)
	}
	req := httptest.NewRequest(method, "/api/action", bytes.NewReader(payload))
	if headerUser != "" {
		req.Header.Set("Mattermost-User-Id", headerUser)
	}
	return req, httptest.NewRecorder()
}

func postActionRequest(t *testing.T, body any, headerUser string) (*http.Request, *httptest.ResponseRecorder) {
	t.Helper()
	return newActionRequest(t, body, http.MethodPost, headerUser)
}

func makeActionBody(userID, channelID, rootID string, ctx map[string]any) map[string]any {
	return map[string]any{
		"user_id":    userID,
		"channel_id": channelID,
		"root_id":    rootID,
		"post_id":    "post-id",
		"context":    ctx,
	}
}

func makeSendContext(actionID, query string, offset int, rootID string, gif giphy.Gif) map[string]any {
	return map[string]any{
		"action":  actionID,
		"query":   query,
		"offset":  offset,
		"root_id": rootID,
		"item": map[string]any{
			"id":         gif.ID,
			"title":      gif.Title,
			"previewUrl": gif.PreviewURL,
			"postUrl":    gif.PostURL,
		},
	}
}

func makePageContext(action, query string, offset int, rootID string) map[string]any {
	return map[string]any{
		"action":  action,
		"query":   query,
		"offset":  offset,
		"root_id": rootID,
	}
}

func decodeActionResponse(t *testing.T, rec *httptest.ResponseRecorder) actionResponse {
	t.Helper()
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	var resp actionResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	return resp
}

func allowChannel(api *plugintest.API, userID, channelID string) {
	api.On("HasPermissionToChannel", userID, channelID, model.PermissionReadChannel).Return(true)
	api.On("HasPermissionToChannel", userID, channelID, model.PermissionCreatePost).Return(true)
}

func TestHandleActionMethodAndAuth(t *testing.T) {
	t.Run("rejects non-POST", func(t *testing.T) {
		api := &plugintest.API{}
		p := newTestPlugin(api, nil)
		req, rec := newActionRequest(t, map[string]any{}, http.MethodGet, "user-id")
		p.handleAction(rec, req)
		assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		resp := decodeActionResponse(t, rec)
		assert.NotEmpty(t, resp.Error)
		api.AssertExpectations(t)
	})

	t.Run("missing user header", func(t *testing.T) {
		api := &plugintest.API{}
		p := newTestPlugin(api, nil)
		req, rec := postActionRequest(t, map[string]any{"user_id": "user-id", "channel_id": "channel-id"}, "")
		p.handleAction(rec, req)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.NotEmpty(t, decodeActionResponse(t, rec).Error)
		api.AssertExpectations(t)
	})

	t.Run("invalid JSON body", func(t *testing.T) {
		api := &plugintest.API{}
		p := newTestPlugin(api, nil)
		req, rec := postActionRequest(t, "{not-json", "user-id")
		p.handleAction(rec, req)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.NotEmpty(t, decodeActionResponse(t, rec).Error)
		api.AssertExpectations(t)
	})

	t.Run("missing body user", func(t *testing.T) {
		api := &plugintest.API{}
		p := newTestPlugin(api, nil)
		req, rec := postActionRequest(t, map[string]any{"channel_id": "channel-id"}, "user-id")
		p.handleAction(rec, req)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.NotEmpty(t, decodeActionResponse(t, rec).Error)
		api.AssertExpectations(t)
	})

	t.Run("user mismatch", func(t *testing.T) {
		api := &plugintest.API{}
		p := newTestPlugin(api, nil)
		req, rec := postActionRequest(t, map[string]any{"user_id": "other-user", "channel_id": "channel-id"}, "user-id")
		p.handleAction(rec, req)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.NotEmpty(t, decodeActionResponse(t, rec).Error)
		api.AssertExpectations(t)
	})

	t.Run("missing channel", func(t *testing.T) {
		api := &plugintest.API{}
		p := newTestPlugin(api, nil)
		req, rec := postActionRequest(t, map[string]any{"user_id": "user-id"}, "user-id")
		p.handleAction(rec, req)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.NotEmpty(t, decodeActionResponse(t, rec).Error)
		api.AssertExpectations(t)
	})
}

func TestHandleActionPermissionDenied(t *testing.T) {
	userID := "user-id"
	channelID := "channel-id"
	body := makeActionBody(userID, channelID, "", makeSendContext("send_0", "cats", 0, "", fakeGif(0)))

	t.Run("read channel denied", func(t *testing.T) {
		api := &plugintest.API{}
		api.On("HasPermissionToChannel", userID, channelID, model.PermissionReadChannel).Return(false)
		p := newTestPlugin(api, nil)
		req, rec := postActionRequest(t, body, userID)
		p.handleAction(rec, req)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.NotEmpty(t, decodeActionResponse(t, rec).Error)
		api.AssertNotCalled(t, "CreatePost", mock.Anything)
		api.AssertNotCalled(t, "HasPermissionToChannel", userID, channelID, model.PermissionCreatePost)
		api.AssertExpectations(t)
	})

	t.Run("create post denied", func(t *testing.T) {
		api := &plugintest.API{}
		api.On("HasPermissionToChannel", userID, channelID, model.PermissionReadChannel).Return(true)
		api.On("HasPermissionToChannel", userID, channelID, model.PermissionCreatePost).Return(false)
		p := newTestPlugin(api, nil)
		req, rec := postActionRequest(t, body, userID)
		p.handleAction(rec, req)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.NotEmpty(t, decodeActionResponse(t, rec).Error)
		api.AssertNotCalled(t, "CreatePost", mock.Anything)
		api.AssertExpectations(t)
	})
}

func TestHandleActionSendSuccess(t *testing.T) {
	userID := "user-id"
	channelID := "channel-id"
	rootID := "root-id"
	gif := fakeGif(0)
	gif.Title = "cat [dance]\nline"
	gif.PostURL = "https://media2.giphy.com/media/abc/giphy.gif"
	gif.PreviewURL = "https://media2.giphy.com/media/abc/200w.gif"

	api := &plugintest.API{}
	allowChannel(api, userID, channelID)
	api.On("KVSetWithOptions", "send:user-id:post-id", mock.Anything, model.PluginKVSetOptions{Atomic: true, ExpireInSeconds: 300}).Return(true, nil).Once()
	var createdPost *model.Post
	api.On("CreatePost", mock.MatchedBy(func(post *model.Post) bool {
		createdPost = post
		return true
	})).Return(&model.Post{Id: "created-id"}, nil)
	api.On("DeleteEphemeralPost", userID, "post-id")

	p := newTestPlugin(api, &fakeGiphyClient{})
	req, rec := postActionRequest(t, makeActionBody(userID, channelID, "", makeSendContext("send_0", "cats", 0, rootID, gif)), userID)
	p.handleAction(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decodeActionResponse(t, rec)
	assert.Empty(t, resp.Error)
	assert.Empty(t, resp.EphemeralText)
	assert.Nil(t, resp.Update)
	api.AssertCalled(t, "DeleteEphemeralPost", userID, "post-id")

	require.NotNil(t, createdPost)
	assert.Equal(t, userID, createdPost.UserId)
	assert.Equal(t, channelID, createdPost.ChannelId)
	assert.Equal(t, rootID, createdPost.RootId)
	assert.Equal(t, "![cat (dance) line](https://media2.giphy.com/media/abc/giphy.gif)", createdPost.Message)
	assert.NotContains(t, createdPost.Message, "\n")
	api.AssertExpectations(t)
}

func TestHandleActionSendRootFallbackAndEmptyTitle(t *testing.T) {
	userID := "user-id"
	channelID := "channel-id"
	gif := fakeGif(1)
	gif.Title = ""

	api := &plugintest.API{}
	allowChannel(api, userID, channelID)
	api.On("KVSetWithOptions", "send:user-id:post-id", mock.Anything, model.PluginKVSetOptions{Atomic: true, ExpireInSeconds: 300}).Return(true, nil).Once()
	var createdPost *model.Post
	api.On("CreatePost", mock.MatchedBy(func(post *model.Post) bool {
		createdPost = post
		return true
	})).Return(&model.Post{Id: "created-id"}, nil)
	api.On("DeleteEphemeralPost", userID, "post-id")

	ctx := makeSendContext("send_0", "cats", 0, "", gif)
	p := newTestPlugin(api, &fakeGiphyClient{})
	req, rec := postActionRequest(t, makeActionBody(userID, channelID, "request-root", ctx), userID)
	p.handleAction(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	require.NotNil(t, createdPost)
	assert.Equal(t, "request-root", createdPost.RootId)
	assert.Equal(t, "![GIF](https://media.giphy.com/media/1/giphy.gif)", createdPost.Message)
	api.AssertCalled(t, "DeleteEphemeralPost", userID, "post-id")
	api.AssertExpectations(t)
}

func TestHandleActionSendRejectsUnsafeContext(t *testing.T) {
	userID := "user-id"
	channelID := "channel-id"

	valid := fakeGif(0)
	unsafeURL := fakeGif(1)
	unsafeURL.PostURL = "https://evil.example/giphy.gif"
	httpURL := fakeGif(2)
	httpURL.PostURL = "http://media.giphy.com/media/2/giphy.gif"
	lookalike := fakeGif(3)
	lookalike.PostURL = "https://media.giphy.com.evil.example/media/3/giphy.gif"
	missingURL := fakeGif(4)
	missingURL.PostURL = ""

	tests := []struct {
		name string
		ctx  map[string]any
	}{
		{name: "arbitrary URL host", ctx: makeSendContext("send_0", "cats", 0, "", unsafeURL)},
		{name: "http URL", ctx: makeSendContext("send_0", "cats", 0, "", httpURL)},
		{name: "lookalike host", ctx: makeSendContext("send_0", "cats", 0, "", lookalike)},
		{name: "empty post URL", ctx: makeSendContext("send_0", "cats", 0, "", missingURL)},
		{name: "invalid send index", ctx: makeSendContext("send_12", "cats", 0, "", valid)},
		{name: "non canonical send index", ctx: makeSendContext("send_00", "cats", 0, "", valid)},
		{name: "unknown action", ctx: makePageContext("delete_all", "cats", 0, "")},
		{name: "invalid offset", ctx: makeSendContext("send_0", "cats", blocks.MaxOffset+1, "", valid)},
		{name: "negative offset", ctx: map[string]any{
			"action":  "next",
			"query":   "cats",
			"offset":  -12,
			"root_id": "",
		}},
		{name: "missing context", ctx: nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			api := &plugintest.API{}
			allowChannel(api, userID, channelID)
			p := newTestPlugin(api, &fakeGiphyClient{})
			req, rec := postActionRequest(t, makeActionBody(userID, channelID, "", tc.ctx), userID)
			p.handleAction(rec, req)
			assert.Equal(t, http.StatusBadRequest, rec.Code)
			resp := decodeActionResponse(t, rec)
			assert.NotEmpty(t, resp.Error)
			api.AssertNotCalled(t, "CreatePost", mock.Anything)
			api.AssertExpectations(t)
		})
	}
}

func TestHandleActionSendRetryAfterCreatePostError(t *testing.T) {
	userID := "user-id"
	channelID := "channel-id"
	api := &plugintest.API{}
	allowChannel(api, userID, channelID)
	var claim []byte
	api.On("KVSetWithOptions", "send:user-id:post-id", mock.Anything, model.PluginKVSetOptions{Atomic: true, ExpireInSeconds: 300}).Run(func(args mock.Arguments) {
		claim = args.Get(1).([]byte)
	}).Return(true, nil).Twice()
	api.On("KVCompareAndDelete", "send:user-id:post-id", mock.Anything).Run(func(args mock.Arguments) {
		assert.Equal(t, claim, args.Get(1))
	}).Return(true, nil).Once()
	api.On("CreatePost", mock.Anything).Return((*model.Post)(nil), &model.AppError{Message: "failed"}).Once()
	api.On("CreatePost", mock.Anything).Return(&model.Post{Id: "created"}, nil).Once()
	api.On("DeleteEphemeralPost", userID, "post-id").Once()

	p := newTestPlugin(api, &fakeGiphyClient{})
	body := makeActionBody(userID, channelID, "", makeSendContext("send_0", "cats", 0, "", fakeGif(0)))
	req, rec := postActionRequest(t, body, userID)
	p.handleAction(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decodeActionResponse(t, rec)
	assert.NotEmpty(t, resp.Error)
	assert.Nil(t, resp.Update)
	api.AssertNotCalled(t, "DeleteEphemeralPost", userID, "post-id")

	req, rec = postActionRequest(t, body, userID)
	p.handleAction(rec, req)
	assert.Empty(t, decodeActionResponse(t, rec).Error)
	api.AssertExpectations(t)
}

func TestHandleActionNextPagination(t *testing.T) {
	userID := "user-id"
	channelID := "channel-id"
	rootID := "root-id"

	client := &fakeGiphyClient{searchItems: fakeGifs(12)}
	var updatedPost *model.Post
	api := &plugintest.API{}
	allowChannel(api, userID, channelID)
	api.On("UpdateEphemeralPost", userID, mock.MatchedBy(func(post *model.Post) bool {
		updatedPost = post
		return true
	})).Return((*model.Post)(nil))
	p := newTestPlugin(api, client)

	req, rec := postActionRequest(t, makeActionBody(userID, channelID, "", makePageContext(blocks.ActionNext, "cats", 0, rootID)), userID)
	p.handleAction(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decodeActionResponse(t, rec)
	assert.Nil(t, resp.Update)
	assert.Empty(t, resp.Error)
	assert.Empty(t, resp.EphemeralText)

	calls := client.searches()
	require.Len(t, calls, 1)
	assert.Equal(t, "cats", calls[0].query)
	assert.Equal(t, 12, calls[0].offset)
	assert.Equal(t, 12, calls[0].limit)

	require.NotNil(t, updatedPost)
	assert.Equal(t, "post-id", updatedPost.Id)
	assert.Equal(t, "bot-id", updatedPost.UserId)
	assert.Equal(t, channelID, updatedPost.ChannelId)
	assert.Equal(t, rootID, updatedPost.RootId)
	require.NoError(t, model.ValidateMmBlocksActions(updatedPost))
	blocksProp, ok := updatedPost.Props[model.PostPropsMmBlocks].([]any)
	require.True(t, ok)
	assert.NotEmpty(t, blocksProp)
	actionsProp, ok := updatedPost.Props[model.PostPropsMmBlocksActions].(map[string]any)
	require.True(t, ok)
	assert.Contains(t, actionsProp, blocks.ActionPrev)
	assert.Contains(t, actionsProp, blocks.ActionNext)
	assert.Contains(t, actionsProp, "send_11")
	nextCtx := actionsProp[blocks.ActionNext].(map[string]any)["context"].(map[string]any)
	require.NotNil(t, nextCtx)
	assert.Equal(t, 12, nextCtx["offset"])
	assert.Equal(t, rootID, nextCtx["root_id"])
	api.AssertExpectations(t)
}

func TestHandleActionNextNoMoreResults(t *testing.T) {
	userID := "user-id"
	channelID := "channel-id"
	client := &fakeGiphyClient{searchItems: nil}
	api := &plugintest.API{}
	allowChannel(api, userID, channelID)
	p := newTestPlugin(api, client)

	req, rec := postActionRequest(t, makeActionBody(userID, channelID, "", makePageContext(blocks.ActionNext, "cats", 0, "root-id")), userID)
	p.handleAction(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decodeActionResponse(t, rec)
	assert.Nil(t, resp.Update)
	assert.Contains(t, resp.EphemeralText, "No more GIFs")
	require.Len(t, client.searches(), 1)
	assert.Equal(t, 12, client.searches()[0].offset)
	api.AssertExpectations(t)
}

func TestHandleActionPaginationGiphyError(t *testing.T) {
	userID := "user-id"
	channelID := "channel-id"
	client := &fakeGiphyClient{searchErr: giphy.ErrRateLimited}
	api := &plugintest.API{}
	allowChannel(api, userID, channelID)
	p := newTestPlugin(api, client)

	req, rec := postActionRequest(t, makeActionBody(userID, channelID, "", makePageContext(blocks.ActionNext, "cats", 0, "root-id")), userID)
	p.handleAction(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decodeActionResponse(t, rec)
	assert.Nil(t, resp.Update)
	assert.Contains(t, resp.EphemeralText, "rate limit")
	assert.Contains(t, resp.EphemeralText, "`/gif`")
	api.AssertExpectations(t)
}

func TestHandleActionPrev(t *testing.T) {
	userID := "user-id"
	channelID := "channel-id"
	rootID := "root-id"

	t.Run("prev on first page", func(t *testing.T) {
		client := &fakeGiphyClient{}
		api := &plugintest.API{}
		allowChannel(api, userID, channelID)
		p := newTestPlugin(api, client)
		req, rec := postActionRequest(t, makeActionBody(userID, channelID, "", makePageContext(blocks.ActionPrev, "cats", 0, rootID)), userID)
		p.handleAction(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
		resp := decodeActionResponse(t, rec)
		assert.Nil(t, resp.Update)
		assert.Contains(t, resp.EphemeralText, "first page")
		assert.Empty(t, client.searches())
		api.AssertExpectations(t)
	})

	t.Run("prev from second page", func(t *testing.T) {
		client := &fakeGiphyClient{searchItems: fakeGifs(12)}
		var updatedPost *model.Post
		api := &plugintest.API{}
		allowChannel(api, userID, channelID)
		api.On("UpdateEphemeralPost", userID, mock.MatchedBy(func(post *model.Post) bool {
			updatedPost = post
			return true
		})).Return((*model.Post)(nil))
		p := newTestPlugin(api, client)
		req, rec := postActionRequest(t, makeActionBody(userID, channelID, "", makePageContext(blocks.ActionPrev, "cats", 12, rootID)), userID)
		p.handleAction(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
		resp := decodeActionResponse(t, rec)
		assert.Nil(t, resp.Update)
		assert.Empty(t, resp.Error)
		require.Len(t, client.searches(), 1)
		assert.Equal(t, 0, client.searches()[0].offset)
		require.NotNil(t, updatedPost)
		require.NoError(t, model.ValidateMmBlocksActions(updatedPost))
		actionsProp := updatedPost.Props[model.PostPropsMmBlocksActions].(map[string]any)
		assert.NotContains(t, actionsProp, blocks.ActionPrev)
		assert.Contains(t, actionsProp, blocks.ActionNext)
		sendCtx := actionsProp["send_0"].(map[string]any)["context"].(map[string]any)
		assert.Equal(t, rootID, sendCtx["root_id"])
		api.AssertExpectations(t)
	})
}

func TestHandleActionPageGiphyNotConfigured(t *testing.T) {
	userID := "user-id"
	channelID := "channel-id"
	api := &plugintest.API{}
	allowChannel(api, userID, channelID)
	p := newTestPlugin(api, nil)
	req, rec := postActionRequest(t, makeActionBody(userID, channelID, "", makePageContext(blocks.ActionNext, "cats", 0, "")), userID)
	p.handleAction(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decodeActionResponse(t, rec)
	assert.Contains(t, resp.Error, "not configured")
	assert.Nil(t, resp.Update)
	api.AssertExpectations(t)
}

func TestDecodeActionRequestPromotesContextAndRoot(t *testing.T) {
	body := makeActionBody("user-id", "channel-id", "root-id", makePageContext("next", "cats", 0, "root-id"))
	req, _ := postActionRequest(t, body, "user-id")
	var decoded actionRequest
	require.NoError(t, json.NewDecoder(req.Body).Decode(&decoded))
	assert.Equal(t, "user-id", decoded.UserId)
	assert.Equal(t, "channel-id", decoded.ChannelId)
	assert.Equal(t, "root-id", decoded.RootId)
	require.NotNil(t, decoded.Context)
	assert.Equal(t, "next", decoded.Context["action"])
}

func TestSendConcurrentCallbacks(t *testing.T) {
	api := &plugintest.API{}
	allowChannel(api, "u", "c")
	opts := model.PluginKVSetOptions{Atomic: true, ExpireInSeconds: 300}
	api.On("KVSetWithOptions", "send:u:post-id", mock.Anything, opts).Return(true, nil).Once()
	api.On("KVSetWithOptions", "send:u:post-id", mock.Anything, opts).Return(false, nil).Twice()
	started, finish := make(chan struct{}), make(chan struct{})
	api.On("CreatePost", mock.Anything).Run(func(mock.Arguments) {
		close(started)
		<-finish
	}).Return(&model.Post{Id: "created"}, nil).Once()
	api.On("DeleteEphemeralPost", "u", "post-id").Once()

	p := newTestPlugin(api, &fakeGiphyClient{})
	body := makeActionBody("u", "c", "", makeSendContext("send_0", "cats", 0, "", fakeGif(0)))
	req, rec := postActionRequest(t, body, "u")
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.handleAction(rec, req)
	}()
	<-started
	duplicate := func() {
		req, rec := postActionRequest(t, body, "u")
		p.handleAction(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
	}
	duplicate()
	close(finish)
	<-done
	duplicate()
	assert.Equal(t, http.StatusOK, rec.Code)
	api.AssertExpectations(t)
}

func TestSendClaimFailure(t *testing.T) {
	api := &plugintest.API{}
	allowChannel(api, "u", "c")
	api.On("KVSetWithOptions", "send:u:post-id", mock.Anything, mock.Anything).Return(false, &model.AppError{Message: "unavailable"}).Once()
	p := newTestPlugin(api, &fakeGiphyClient{})
	body := makeActionBody("u", "c", "", makeSendContext("send_0", "cats", 0, "", fakeGif(0)))
	req, rec := postActionRequest(t, body, "u")
	p.handleAction(rec, req)
	assert.NotEmpty(t, decodeActionResponse(t, rec).Error)
	delete(body, "post_id")
	req, rec = postActionRequest(t, body, "u")
	p.handleAction(rec, req)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	api.AssertNotCalled(t, "CreatePost", mock.Anything)
	api.AssertExpectations(t)
}

func TestShortPageNavigation(t *testing.T) {
	api := &plugintest.API{}
	allowChannel(api, "u", "c")
	client := &fakeGiphyClient{searchItems: fakeGifs(12)}
	p := newTestPlugin(api, client)
	payload := blocks.BuildPicker("cats", 12, "", giphy.Page{NextOffset: 15}, nil)
	actions := payload.Actions
	api.On("UpdateEphemeralPost", "u", mock.Anything).Run(func(args mock.Arguments) {
		actions = args.Get(1).(*model.Post).Props[model.PostPropsMmBlocksActions].(map[string]any)
	}).Return((*model.Post)(nil)).Times(4)
	for i, action := range []string{"next", "next", "prev", "prev"} {
		ctx := actions[action].(map[string]any)["context"].(map[string]any)
		req, rec := postActionRequest(t, makeActionBody("u", "c", "", ctx), "u")
		p.handleAction(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		require.Equal(t, []int{15, 27, 15, 12}[i], client.searches()[i].offset)
	}
	api.AssertExpectations(t)
}
