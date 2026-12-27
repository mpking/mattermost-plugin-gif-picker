package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/pluginapi"

	"github.com/mpking/mattermost-plugin-gif-picker/server/blocks"
	"github.com/mpking/mattermost-plugin-gif-picker/server/giphy"
)

const (
	msgNotConfigured = "GIF search is not configured. Ask a System Admin to set the GIPHY API key in the plugin settings."
	msgRateLimited   = "GIPHY rate limit reached. Please wait a moment and try `/gif` again."
	msgUpstream      = "GIF search failed. Please try `/gif` again in a moment."
)

func (p *Plugin) ensureBot() error {
	if p.client == nil {
		p.client = pluginapi.NewClient(p.API, p.Driver)
	}
	botID, err := p.client.Bot.EnsureBot(&model.Bot{
		Username:    "gif-picker",
		DisplayName: "GIF Picker",
		Description: "Bot account for the GIF Picker plugin.",
	})
	if err != nil {
		return fmt.Errorf("failed to ensure bot: %w", err)
	}
	p.botID = botID
	return nil
}

func (p *Plugin) RegisterCommands() error {
	if err := p.API.UnregisterCommand("", "gif"); err != nil {
		p.API.LogWarn("Unable to unregister existing /gif command", "error", err.Error())
	}
	command := &model.Command{
		Trigger:          "gif",
		DisplayName:      "gif",
		Description:      "Search GIPHY and send a GIF",
		AutoComplete:     true,
		AutoCompleteDesc: "Search GIPHY and send a GIF",
		AutoCompleteHint: "[search terms]",
		AutocompleteData: model.NewAutocompleteData("gif", "[search terms]", "Search GIPHY and send a GIF"),
	}
	return p.API.RegisterCommand(command)
}

func (p *Plugin) executeCommand(_ *plugin.Context, args *model.CommandArgs) (*model.CommandResponse, *model.AppError) {
	if args == nil {
		return &model.CommandResponse{
			ResponseType: model.CommandResponseTypeEphemeral,
			Text:         "Invalid command arguments.",
		}, nil
	}

	if p.API != nil && !p.API.HasPermissionToChannel(args.UserId, args.ChannelId, model.PermissionReadChannel) {
		return &model.CommandResponse{
			ResponseType: model.CommandResponseTypeEphemeral,
			Text:         "You do not have permission to use this command in this channel.",
		}, nil
	}

	query := parseCommandQuery(args.Command)
	if err := blocks.ValidateQuery(query); err != nil {
		p.sendEphemeralText(args, "Search query is too long or contains invalid characters.")
		return &model.CommandResponse{}, nil
	}
	client := p.giphyClient()
	if client == nil {
		return &model.CommandResponse{
			ResponseType: model.CommandResponseTypeEphemeral,
			Text:         msgNotConfigured,
		}, nil
	}

	page, err := fetchGifs(context.Background(), client, query, 0)
	if err != nil {
		p.sendEphemeralText(args, giphyErrorMessage(err))
		return &model.CommandResponse{}, nil
	}

	payload := blocks.BuildPicker(query, 0, args.RootId, page, nil)
	post := &model.Post{
		UserId:    p.ephemeralAuthorID(args.UserId),
		ChannelId: args.ChannelId,
		RootId:    args.RootId,
		Message:   "GIF picker",
		Props:     payload.Props(),
	}
	if p.API != nil {
		p.API.SendEphemeralPost(args.UserId, post)
	}
	return &model.CommandResponse{}, nil
}

func fetchGifs(ctx context.Context, client giphy.Client, query string, offset int) (giphy.Page, error) {
	if strings.TrimSpace(query) == "" {
		return client.Trending(ctx, offset, blocks.PageSize)
	}
	return client.Search(ctx, query, offset, blocks.PageSize)
}

func (p *Plugin) ephemeralAuthorID(fallback string) string {
	if p.botID != "" {
		return p.botID
	}
	return fallback
}

func (p *Plugin) sendEphemeralText(args *model.CommandArgs, text string) {
	if args == nil || p.API == nil {
		return
	}
	p.API.SendEphemeralPost(args.UserId, &model.Post{
		UserId:    p.ephemeralAuthorID(args.UserId),
		ChannelId: args.ChannelId,
		RootId:    args.RootId,
		Message:   text,
	})
}

func giphyErrorMessage(err error) string {
	switch {
	case errors.Is(err, giphy.ErrNotConfigured):
		return msgNotConfigured
	case errors.Is(err, giphy.ErrRateLimited):
		return msgRateLimited
	default:
		return msgUpstream
	}
}

func parseCommandQuery(command string) string {
	trimmed := strings.TrimSpace(command)
	if trimmed == "" {
		return ""
	}

	firstEnd := strings.IndexFunc(trimmed, unicode.IsSpace)
	first := trimmed
	rest := ""
	if firstEnd >= 0 {
		first = trimmed[:firstEnd]
		rest = trimmed[firstEnd:]
	}
	if strings.EqualFold(first, "/gif") || strings.EqualFold(first, "gif") {
		trimmed = strings.TrimSpace(rest)
	}
	return blocks.NormalizeQuery(trimmed)
}
