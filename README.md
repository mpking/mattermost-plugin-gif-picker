# GIF Picker for Mattermost

Search GIPHY or KLIPY, preview animated GIFs, and share them in channels and threads on self-hosted Mattermost. On desktop, choose a GIF and edit your draft before sending. On mobile, type `/gif happy cat` and tap **Send** below a preview.

[Download the latest plugin bundle](https://github.com/mpking/mattermost-plugin-gif-picker/releases/latest) · [Report an issue](https://github.com/mpking/mattermost-plugin-gif-picker/issues)

- **Web/desktop:** Discord-style GIF panel opened from the composer formatting bar (GIF button) or `/gif query`.
- **Mobile:** `/gif [query]` posts an ephemeral Mattermost Blocks picker with Send/Prev/Next controls (mobile app v2.44+; verified on Android 2.47.0).
- **Posting:** Inserts/posts inline Markdown images (`![alt](url)`) using provider-hosted GIF URLs. Posted GIFs default to `downsized_large`, not a 100px thumbnail.
- **No uploads, proxying, or re-hosting:** The plugin does not upload, proxy, or store GIF content server-side.
- **Provider:** Choose GIPHY (default) or KLIPY on web and desktop. Mobile and server-side commands use GIPHY.

## Testing KLIPY in v0.2.0-rc1

The stable v0.1.1 release supports GIPHY only. To test KLIPY, build this branch and install the resulting bundle on a test server. The candidate uses the same plugin ID as v0.1.1.

1. Check your server’s image proxy settings first. [KLIPY requires direct API requests and media delivery](https://docs.klipy.com/integration-requirements). Use KLIPY only where clients fetch media directly or you have written approval for proxying. Check posted Markdown images as well as previews.
2. Create an app key in the [KLIPY Partner Panel](https://partner.klipy.com/). Use a GIF-only integration without ads. The picker expects standard GIF results and preserves their order and URLs.
3. In **System Console → Plugins → GIF Picker**, choose **KLIPY**, enter the KLIPY key, select a filter, and save. Leave the GIPHY key configured if you want mobile or server-side command fallback.
4. Reopen the panel. Confirm **Search KLIPY**, trending previews, keyword search, a second page, and insertion into a draft. Post a GIF in a test channel and check that another client sees it. Avoid sharing request URLs because KLIPY includes the key in the path.
5. Switch back to GIPHY and reopen the panel to verify the original provider.

The plugin sends no Mattermost user identifier to KLIPY. It derives a regional locale from the selected language. Small and medium previews prefer SM and MD. Posted GIFs prefer HD for high quality or original, and MD for medium. A missing size falls back to another available GIF rendition.

## Requirements

- Mattermost Server **12.2.0** self-hosted.
- Mattermost mobile app **v2.44 or newer** for the mobile Blocks picker (tested with Android app 2.47.0).
- For GIPHY and mobile, a **GIPHY API key** from the [GIPHY developer dashboard](https://developers.giphy.com/dashboard/) to search/trend. The plugin can be enabled with an empty key, but pickers report a configuration error until a key is saved. GIPHY development/beta keys are rate-limited (100 requests/hour at the time of writing); request a production key for regular use.
- Plugin uploads enabled on the server (`PluginSettings.EnableUploads` in `config.json`, followed by a server restart, or the equivalent System Console setting).
- For GIPHY, network access from clients to GIPHY (`api.giphy.com` and GIPHY media hosts), or a working Mattermost image proxy that can fetch them.

## Install and configure

1. Download `mattermost-gif-picker-0.1.1.tar.gz` from [GitHub Releases](https://github.com/mpking/mattermost-plugin-gif-picker/releases/tag/v0.1.1) or [build the bundle](#development). The source archives lack the compiled plugin.
2. Disable any existing plugin that registers `/gif`. If you used an early build with a different plugin ID, save your settings first. Mattermost treats `mattermost-gif-picker` as a separate installation.
3. In Mattermost, open **System Console > Plugins > Management**, upload the bundle, and enable **GIF Picker**.
4. Open the plugin settings, enter the selected provider’s API key, choose the rating, language, and image sizes, and save. Reopen the picker to load the new settings.

The authenticated `/api/config` endpoint returns the selected provider’s key to signed-in users for direct browser requests. Treat network captures and configuration dumps as sensitive.

Configuration endpoint behavior: `GET /plugins/mattermost-gif-picker/api/config` requires an authenticated `Mattermost-User-Id` header (`401` otherwise), rejects non-`GET` methods with `405` and `Allow: GET`, returns `503` with `{"error":"not_configured"}` when the selected key is empty (KLIPY also includes `"provider":"klipy"`), and otherwise returns `200` JSON with `Cache-Control: no-store`.

## Usage

### Web and desktop

- Click the **GIF** button in the composer formatting bar, or type `/gif [query]` and press Enter. The browser opens the panel prefilled with `query` in the matching channel or thread composer. If it cannot identify a composer, the server handles the command using the Blocks picker. `/gif` alone opens trending.
- Each time you open the panel, it reloads plugin settings. The panel anchors to the composer, shows trending for an empty query, and searches the selected provider after a short debounce (350ms or more). Scrolling near the bottom loads the next page (up to 24 items per page). If a page fails to load, use **Try again** to retry. Browser requests time out after 15 seconds.
- Keyboard: arrow keys move focus/selection, Enter inserts the selected GIF, Esc closes the panel. Clicking outside also closes it.
- Selecting a GIF inserts Markdown at the composer cursor/selection when available, otherwise appends it with sensible spacing, and closes the panel. **Inserting does not send the message**; press Enter to send as usual.
- The panel uses Mattermost CSS variables/theme classes and shows attribution for the active provider.

### Mobile (Mattermost Blocks)

- Run `/gif` for trending or `/gif query` to search (for example `/gif happy cat`). Multiple words are joined; surrounding quotes are trimmed.
- The server replies with an ephemeral picker for the invoking user only: up to 12 GIFs per page in a 3-column grid with previews and **Send** buttons, plus **Prev**/**Next** pagination and GIPHY attribution.
- **Send** posts the selected GIF as the invoking user in the current channel or thread, then removes the ephemeral picker. To prevent duplicate posts from quick taps, the plugin stores a five-minute marker in Mattermost’s plugin key-value store for that user and picker. The marker contains no GIF or search text. If creating the post fails, the plugin releases the marker for retry.
- Posting requires read-channel and create-post permission in that channel. Missing permissions, missing configuration, rate limits, and upstream errors are reported ephemerally without posting.
- To refine a search, run `/gif <new query>` again. A dedicated search/refine dialog is not required in v1; if your server build does not show one, the command is the supported path.

## Configuration

Settings match `plugin.json`:

| Setting | Type / default | Description |
| --- | --- | --- |
| `Provider` | `giphy` (default) or `klipy` | Web and desktop provider. |
| `KlipyAPIKey` | Secret text, empty by default | KLIPY app key for direct browser requests. |
| `KlipyFilter` | `high` (default), `medium`, `low`, `off` | KLIPY content filter. |
| `GiphyAPIKey` | Text, secret; default empty | GIPHY API key used for server-side (mobile) and browser-side (web) requests. Required to search/trend; empty key is allowed at activation, and pickers report `not_configured` until it is set. |
| `Rating` | Dropdown; default `g`; options `g`, `pg`, `pg-13`, `r`, `none` | GIPHY content rating filter. `none` omits the `rating` parameter from GIPHY requests. |
| `Language` | Dropdown; default `en`; options `en`, `es`, `fr`, `de`, `pt`, `it`, `ja`, `zh`, `ko` | Language passed to GIPHY search/trending. |
| `PostRendition` | Dropdown; default `downsized_large`; options `downsized_large` (high quality, under 8 MB), `downsized` (medium, under 2 MB), `original` | GIPHY rendition used in the Markdown image URL of inserted/posted GIFs. Never the 100px thumbnail rendition. |
| `PreviewRendition` | Dropdown; default `fixed_width_small`; options `fixed_width_small` (100px wide), `fixed_width` (200px wide) | Animated rendition used for picker grid previews (not `_still` images). |

## Development

Prerequisites: Go version in `go.mod`, a C compiler for Go race detection, Node.js 22.x matching `.nvmrc` (currently 22.23.4), npm, and `make`.

```bash
# From the repository/worktree root
make apply                 # propagate plugin.json into server/manifest.go and webapp/src/manifest.ts (generated, gitignored)

# Server
go vet ./server/... ./build/...
go test -race ./server/... ./build/...

# Webapp
cd webapp
npm ci
npm run check-types
npm run lint
npm test
npm run build

# Back to repo root: build server binaries, webapp, and bundle
cd ..
make dist                  # -> dist/mattermost-gif-picker-0.2.0-rc1.tar.gz
```

`scripts/package.sh` runs the server/webapp checks and tests and then builds a stripped plugin bundle, printing the absolute and repo-relative path of the resulting `.tar.gz` (`dist/...`). Use `make apply` before Go/webapp checks if generated manifests are missing.

## Limitations and notes

- **Mobile UI is in-chat, not a native bottom sheet:** Blocks render as an ephemeral message. Layout is limited to 3 columns and 4 rows (up to 12 GIFs per page), with Prev/Next pagination. Refining uses another `/gif <query>` command unless a search action is available.
- The picker uses one provider at a time. Changing the web provider leaves mobile on GIPHY.
- **GIPHY rate limits:** Beta/development keys are limited (100 requests/hour at the time of writing). Each search, trending load, and page fetch consumes requests; the webapp debounces search to reduce calls. HTTP 429 is shown as a rate-limit error with retry, and mobile returns an ephemeral error.
- **GIPHY media and image proxy:** Posted and preview GIF URLs point directly at GIPHY. If Mattermost's image proxy is enabled, it or the client must be able to fetch GIPHY media hosts; if the proxy is disabled, clients fetch GIPHY directly. A restrictive proxy allowlist or blocked GIPHY host prevents images from rendering, and there is no server-side rehost/proxy fallback. Existing posts also depend on the GIPHY URL remaining available.
- **No GIF uploads or GIF storage:** The plugin never uploads GIFs to Mattermost or re-hosts them; Markdown links reference GIPHY URLs.
- **`/gif` conflict:** Only one plugin should register `/gif`; disable old GIF plugins first.
- **API key visibility:** The web panel fetches config from `/api/config` (authenticated, `Cache-Control: no-store`) and calls the selected provider directly with the key. Do not log the key or full GIPHY request URL, and redact it from captured HAR files or screenshots.
- **Browser/mobile support:** Blocks requires mobile app v2.44+ and server 12.2.0. Older mobile apps will not render the picker.

## Attribution and license

- Original code and scaffold in this repository: Apache License 2.0, see `LICENSE`.
- Third-party and starter-template attribution: see `THIRD_PARTY_NOTICES`.
- GIPHY and the "Powered by GIPHY" mark belong to GIPHY, Inc. The plugin's GIPHY integration is subject to GIPHY's API terms; use of the GIPHY API requires your own API key.
