package blocks

import (
	"fmt"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/stretchr/testify/require"

	"github.com/mpking/mattermost-plugin-gif-picker/server/giphy"
)

func TestPickerPayloadPassesMattermostValidation(t *testing.T) {
	gifs := make([]giphy.Gif, 12)
	for i := range gifs {
		gifs[i] = giphy.Gif{
			ID:         fmt.Sprintf("id-%d", i),
			Title:      fmt.Sprintf("gif %d", i),
			PreviewURL: fmt.Sprintf("https://media.giphy.com/media/%d/200w.gif", i),
			PostURL:    fmt.Sprintf("https://media.giphy.com/media/%d/giphy.gif", i),
		}
	}

	payload := BuildPicker("cats", PageSize, "rootid123", giphy.Page{Items: gifs, NextOffset: 2 * PageSize}, nil)
	post := &model.Post{
		Message: "GIF picker",
		Props:   payload.Props(),
	}

	require.NoError(t, model.ValidateMmBlocksActions(post))
	require.LessOrEqual(t, CountBlocks(payload.Blocks), MaxTotalBlocks)
	require.LessOrEqual(t, len(payload.Actions), MaxActions)
}
