import manifest from 'manifest';

export const PLUGIN_ID = manifest.id;

export const CONFIG_URL = `/plugins/${PLUGIN_ID}/api/config`;
export const GIPHY_ATTRIBUTION_URL = `/plugins/${PLUGIN_ID}/public/powered-by-giphy.png`;

export const PAGE_LIMIT = 24;
export const SEARCH_DEBOUNCE_MS = 350;
export const SCROLL_LOAD_THRESHOLD_PX = 120;
export const PANEL_WIDTH_PX = 450;
export const PANEL_MAX_HEIGHT_PX = 460;
export const PANEL_GAP_PX = 8;
