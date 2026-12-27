package main

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mpking/mattermost-plugin-gif-picker/server/blocks"
	"github.com/mpking/mattermost-plugin-gif-picker/server/giphy"
)

type giphyCall struct {
	query  string
	offset int
	limit  int
}

type fakeGiphyClient struct {
	mu            sync.Mutex
	searchCalls   []giphyCall
	trendingCalls []giphyCall
	searchItems   []giphy.Gif
	searchErr     error
	trendingItems []giphy.Gif
	trendingErr   error
}

func fakePage(items []giphy.Gif, offset, limit int) giphy.Page {
	page := giphy.Page{Items: items}
	if len(items) == limit {
		page.NextOffset = offset + limit
	}
	return page
}

func (f *fakeGiphyClient) Search(_ context.Context, query string, offset, limit int) (giphy.Page, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.searchCalls = append(f.searchCalls, giphyCall{query: query, offset: offset, limit: limit})
	return fakePage(f.searchItems, offset, limit), f.searchErr
}

func (f *fakeGiphyClient) Trending(_ context.Context, offset, limit int) (giphy.Page, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.trendingCalls = append(f.trendingCalls, giphyCall{offset: offset, limit: limit})
	return fakePage(f.trendingItems, offset, limit), f.trendingErr
}

func (f *fakeGiphyClient) searches() []giphyCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]giphyCall(nil), f.searchCalls...)
}

func (f *fakeGiphyClient) trendings() []giphyCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]giphyCall(nil), f.trendingCalls...)
}

func fakeGif(i int) giphy.Gif {
	return giphy.Gif{
		ID:         fmt.Sprintf("gif-%d", i),
		Title:      fmt.Sprintf("GIF %d", i),
		PreviewURL: fmt.Sprintf("https://media.giphy.com/media/%d/200w.gif", i),
		PostURL:    fmt.Sprintf("https://media.giphy.com/media/%d/giphy.gif", i),
		Width:      200,
		Height:     150,
	}
}

func fakeGifs(n int) []giphy.Gif {
	gifs := make([]giphy.Gif, 0, n)
	for i := 0; i < n; i++ {
		gifs = append(gifs, fakeGif(i))
	}
	return gifs
}

func newTestPlugin(api *plugintest.API, client giphy.Client) *Plugin {
	p := &Plugin{
		giphy: client,
		botID: "bot-id",
	}
	p.SetAPI(api)
	return p
}

func commandArgs(command string) *model.CommandArgs {
	return &model.CommandArgs{
		UserId:    "user-id",
		ChannelId: "channel-id",
		TeamId:    "team-id",
		RootId:    "root-id",
		Command:   command,
	}
}

func allowCommand(api *plugintest.API) {
	api.On("HasPermissionToChannel", "user-id", "channel-id", model.PermissionReadChannel).Return(true)
}

func TestParseCommandQuery(t *testing.T) {
	tests := []struct {
		name    string
		command string
		want    string
	}{
		{name: "simple", command: "/gif cats", want: "cats"},
		{name: "multiple words", command: "/gif happy   cats  dancing", want: "happy cats dancing"},
		{name: "double quotes", command: `/gif "happy cats"`, want: "happy cats"},
		{name: "single quotes", command: `/gif 'happy cats'`, want: "happy cats"},
		{name: "empty trigger", command: "/gif", want: ""},
		{name: "empty quoted", command: `/gif ""`, want: ""},
		{name: "empty command", command: "   ", want: ""},
		{name: "without trigger", command: "happy cats", want: "happy cats"},
		{name: "case insensitive trigger", command: "/GIF Cats", want: "Cats"},
		{name: "query word gif", command: "/gif gif", want: "gif"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, parseCommandQuery(tc.command))
		})
	}
}

func TestExecuteCommandNotConfigured(t *testing.T) {
	api := &plugintest.API{}
	allowCommand(api)
	p := newTestPlugin(api, nil)

	resp, appErr := p.executeCommand(nil, commandArgs("/gif cats"))
	require.Nil(t, appErr)
	require.NotNil(t, resp)
	assert.Equal(t, model.CommandResponseTypeEphemeral, resp.ResponseType)
	assert.Contains(t, resp.Text, "not configured")
	assert.Contains(t, resp.Text, "GIPHY")
	api.AssertExpectations(t)
}

func TestExecuteCommandGiphyErrors(t *testing.T) {
	tests := []struct {
		name        string
		err         error
		wantMessage string
		wantHint    string
	}{
		{name: "rate limited", err: giphy.ErrRateLimited, wantMessage: "rate limit", wantHint: "try `/gif` again"},
		{name: "upstream", err: fmt.Errorf("wrapped: %w", giphy.ErrUpstream), wantMessage: "GIF search failed", wantHint: "try `/gif` again"},
		{name: "not configured", err: giphy.ErrNotConfigured, wantMessage: "not configured", wantHint: "GIPHY API key"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			api := &plugintest.API{}
			allowCommand(api)
			client := &fakeGiphyClient{searchErr: tc.err, trendingErr: tc.err}
			p := newTestPlugin(api, client)

			var sentPost *model.Post
			api.On("SendEphemeralPost", "user-id", mock.MatchedBy(func(post *model.Post) bool {
				sentPost = post
				return true
			})).Return((*model.Post)(nil))

			resp, appErr := p.executeCommand(nil, commandArgs("/gif cats"))
			require.Nil(t, appErr)
			require.NotNil(t, resp)
			assert.Equal(t, "", resp.ResponseType)
			assert.Equal(t, "", resp.Text)
			require.NotNil(t, sentPost)
			assert.Contains(t, sentPost.Message, tc.wantMessage)
			assert.Contains(t, sentPost.Message, tc.wantHint)
			assert.Equal(t, "bot-id", sentPost.UserId)
			assert.Equal(t, "channel-id", sentPost.ChannelId)
			assert.Equal(t, "root-id", sentPost.RootId)
			require.Len(t, client.searches(), 1)
			assert.Equal(t, "cats", client.searches()[0].query)
			api.AssertExpectations(t)
		})
	}
}

func TestExecuteCommandSearchSuccess(t *testing.T) {
	api := &plugintest.API{}
	allowCommand(api)
	client := &fakeGiphyClient{searchItems: fakeGifs(12)}
	p := newTestPlugin(api, client)

	var sentUserID string
	var sentPost *model.Post
	api.On("SendEphemeralPost", "user-id", mock.MatchedBy(func(post *model.Post) bool {
		sentPost = post
		return true
	})).Run(func(args mock.Arguments) {
		sentUserID = args.String(0)
	}).Return(&model.Post{Id: "ephemeral-id"})

	resp, appErr := p.executeCommand(nil, commandArgs(`/gif "happy cats"`))
	require.Nil(t, appErr)
	require.NotNil(t, resp)
	assert.Equal(t, "", resp.ResponseType)
	assert.Equal(t, "", resp.Text)
	assert.Equal(t, "user-id", sentUserID)

	require.NotNil(t, sentPost)
	assert.Equal(t, "bot-id", sentPost.UserId)
	assert.Equal(t, "channel-id", sentPost.ChannelId)
	assert.Equal(t, "root-id", sentPost.RootId)
	assert.NotEmpty(t, sentPost.Message)

	calls := client.searches()
	require.Len(t, calls, 1)
	assert.Equal(t, "happy cats", calls[0].query)
	assert.Equal(t, 0, calls[0].offset)
	assert.Equal(t, 12, calls[0].limit)

	blocksProp, ok := sentPost.Props[model.PostPropsMmBlocks].([]any)
	require.True(t, ok)
	assert.NotEmpty(t, blocksProp)
	actionsProp, ok := sentPost.Props[model.PostPropsMmBlocksActions].(map[string]any)
	require.True(t, ok)
	assert.LessOrEqual(t, len(actionsProp), 50)
	assert.Contains(t, actionsProp, "send_0")

	require.NoError(t, model.ValidateMmBlocksActions(sentPost))
	api.AssertExpectations(t)
}

func TestExecuteCommandTrendingSuccess(t *testing.T) {
	api := &plugintest.API{}
	allowCommand(api)
	client := &fakeGiphyClient{trendingItems: fakeGifs(3)}
	p := newTestPlugin(api, client)

	var sentPost *model.Post
	api.On("SendEphemeralPost", "user-id", mock.MatchedBy(func(post *model.Post) bool {
		sentPost = post
		return true
	})).Return((*model.Post)(nil))

	resp, appErr := p.executeCommand(nil, commandArgs("/gif"))
	require.Nil(t, appErr)
	require.NotNil(t, resp)
	require.NotNil(t, sentPost)

	calls := client.trendings()
	require.Len(t, calls, 1)
	assert.Equal(t, 0, calls[0].offset)
	assert.Equal(t, 12, calls[0].limit)
	assert.Empty(t, client.searches())

	actionsProp := sentPost.Props[model.PostPropsMmBlocksActions].(map[string]any)
	assert.Contains(t, actionsProp, "send_0")
	assert.NotContains(t, actionsProp, blocks.ActionNext)
	api.AssertExpectations(t)
}

func TestExecuteCommandPermissionDenied(t *testing.T) {
	api := &plugintest.API{}
	api.On("HasPermissionToChannel", "user-id", "channel-id", model.PermissionReadChannel).Return(false)
	client := &fakeGiphyClient{searchItems: fakeGifs(1)}
	p := newTestPlugin(api, client)

	resp, appErr := p.executeCommand(nil, commandArgs("/gif cats"))
	require.Nil(t, appErr)
	require.NotNil(t, resp)
	assert.Equal(t, model.CommandResponseTypeEphemeral, resp.ResponseType)
	assert.Contains(t, resp.Text, "permission")
	assert.Empty(t, client.searches())
	api.AssertExpectations(t)
}

func TestExecuteCommandRejectsOverlongQuery(t *testing.T) {
	api := &plugintest.API{}
	allowCommand(api)
	var sentPost *model.Post
	api.On("SendEphemeralPost", "user-id", mock.MatchedBy(func(post *model.Post) bool {
		sentPost = post
		return true
	})).Return((*model.Post)(nil))
	client := &fakeGiphyClient{searchItems: fakeGifs(1)}
	p := newTestPlugin(api, client)

	longQuery := "/gif " + strings.Repeat("a", 300)
	resp, appErr := p.executeCommand(nil, commandArgs(longQuery))
	require.Nil(t, appErr)
	require.NotNil(t, resp)
	assert.Equal(t, "", resp.ResponseType)
	require.NotNil(t, sentPost)
	assert.Contains(t, sentPost.Message, "too long")
	assert.Empty(t, client.searches())
	api.AssertExpectations(t)
}

func TestRegisterCommands(t *testing.T) {
	api := &plugintest.API{}
	var registered *model.Command
	api.On("UnregisterCommand", "", "gif").Return(nil)
	api.On("RegisterCommand", mock.MatchedBy(func(cmd *model.Command) bool {
		registered = cmd
		return true
	})).Return(nil)

	p := newTestPlugin(api, nil)
	require.NoError(t, p.RegisterCommands())

	require.NotNil(t, registered)
	assert.Equal(t, "gif", registered.Trigger)
	assert.Equal(t, true, registered.AutoComplete)
	assert.Equal(t, "Search GIPHY and send a GIF", registered.AutoCompleteDesc)
	assert.Equal(t, "[search terms]", registered.AutoCompleteHint)
	assert.Equal(t, "Search GIPHY and send a GIF", registered.Description)
	require.NotNil(t, registered.AutocompleteData)
	assert.Equal(t, "gif", registered.AutocompleteData.Trigger)
	assert.Equal(t, "[search terms]", registered.AutocompleteData.Hint)
	api.AssertExpectations(t)
}

func TestEnsureBot(t *testing.T) {
	api := &plugintest.API{}
	api.On("GetServerVersion").Return("12.2.0")
	api.On("KVSetWithOptions", mock.Anything, mock.Anything, mock.Anything).Return(true, nil)
	api.On("EnsureBotUser", mock.MatchedBy(func(bot *model.Bot) bool {
		return bot.Username == "gif-picker"
	})).Return("resolved-bot-id", nil)

	p := newTestPlugin(api, nil)
	require.NoError(t, p.ensureBot())
	assert.Equal(t, "resolved-bot-id", p.botID)
	api.AssertExpectations(t)
}
