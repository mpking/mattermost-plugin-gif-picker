import {CONFIG_URL, PAGE_LIMIT} from './constants';

export type GifItem = {
    id: string;
    title: string;
    previewUrl: string;
    postUrl: string;
    width: number;
    height: number;
};

export type PickerConfig = {
    provider: string;
    apiKey: string;
    rating: string;
    language: string;
    previewRendition: string;
    postRendition: string;
    clickBehavior: string;
};

export type GifPage = {
    items: GifItem[];
    hasMore: boolean;
    nextOffset: number;
};

export type GiphyErrorKind = 'not_configured' | 'rate_limited' | 'network' | 'upstream' | 'invalid_response';

export class GiphyRequestError extends Error {
    readonly kind: GiphyErrorKind;
    readonly status?: number;

    constructor(kind: GiphyErrorKind, message: string, status?: number) {
        super(message);
        this.name = 'GiphyRequestError';
        this.kind = kind;
        this.status = status;
    }
}

export type FetchGifsParams = {
    config: PickerConfig;
    query: string;
    offset: number;
    limit?: number;
    signal?: AbortSignal;
};

const GIPHY_BASE_URL = 'https://api.giphy.com/v1/gifs';
const DEFAULT_RATING = 'g';
const DEFAULT_LANGUAGE = 'en';
const DEFAULT_PREVIEW_RENDITION = 'fixed_width_small';
const DEFAULT_POST_RENDITION = 'downsized_large';
const DEFAULT_PROVIDER = 'giphy';
const DEFAULT_CLICK_BEHAVIOR = 'insert';

type UnknownRecord = Record<string, unknown>;

function isRecord(value: unknown): value is UnknownRecord {
    return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function asNonEmptyString(value: unknown): string | undefined {
    if (typeof value !== 'string') {
        return undefined;
    }
    const trimmed = value.trim();
    return trimmed === '' ? undefined : trimmed;
}

export function sanitizeTitle(value: unknown): string {
    if (typeof value !== 'string') {
        return 'GIF';
    }

    const sanitized = value.
        replace(/[\r\n]+/g, ' ').
        replace(/\[/g, '(').
        replace(/\]/g, ')').
        replace(/\\/g, '/').
        replace(/\s+/g, ' ').
        trim();

    return sanitized === '' ? 'GIF' : sanitized;
}

function parseDimension(value: unknown): number {
    if (typeof value === 'number') {
        return Number.isFinite(value) && value > 0 ? Math.round(value) : 0;
    }
    if (typeof value === 'string') {
        const trimmed = value.trim();
        if (trimmed === '') {
            return 0;
        }
        const parsed = Number(trimmed);
        return Number.isFinite(parsed) && parsed > 0 ? Math.round(parsed) : 0;
    }
    return 0;
}

function parseNonNegativeInteger(value: unknown): number | undefined {
    if (typeof value === 'number') {
        return Number.isFinite(value) && value >= 0 ? Math.floor(value) : undefined;
    }
    if (typeof value === 'string' && value.trim() !== '') {
        const parsed = Number(value);
        return Number.isFinite(parsed) && parsed >= 0 ? Math.floor(parsed) : undefined;
    }
    return undefined;
}

function getImageRendition(images: unknown, rendition: string): UnknownRecord | undefined {
    if (!isRecord(images)) {
        return undefined;
    }
    const candidate = images[rendition];
    return isRecord(candidate) ? candidate : undefined;
}

function isHttpsUrl(value: string): boolean {
    try {
        return new URL(value).protocol === 'https:';
    } catch {
        return false;
    }
}

function mapGifItem(raw: unknown, config: PickerConfig): GifItem | null {
    if (!isRecord(raw)) {
        return null;
    }

    const images = raw.images;
    const previewRendition = asNonEmptyString(config.previewRendition) ?? DEFAULT_PREVIEW_RENDITION;
    const postRendition = asNonEmptyString(config.postRendition) ?? DEFAULT_POST_RENDITION;
    const preview = getImageRendition(images, previewRendition);
    const post = getImageRendition(images, postRendition);
    const previewUrl = asNonEmptyString(preview?.url);
    const postUrl = asNonEmptyString(post?.url);

    if (!previewUrl || !postUrl || !isHttpsUrl(previewUrl) || !isHttpsUrl(postUrl)) {
        return null;
    }

    const original = getImageRendition(images, 'original');
    const width = parseDimension(original?.width) || parseDimension(preview?.width) || 0;
    const height = parseDimension(original?.height) || parseDimension(preview?.height) || 0;
    const rawId = raw.id;
    const id = typeof rawId === 'string' ? rawId : String(rawId ?? '');

    return {
        id,
        title: sanitizeTitle(raw.title),
        previewUrl,
        postUrl,
        width,
        height,
    };
}

export function isAbortError(error: unknown): boolean {
    if (typeof DOMException !== 'undefined' && error instanceof DOMException) {
        return error.name === 'AbortError';
    }
    return isRecord(error) && error.name === 'AbortError';
}

function normalizePickerConfig(raw: unknown): PickerConfig {
    if (!isRecord(raw)) {
        throw new GiphyRequestError('invalid_response', 'GIPHY configuration response was invalid.');
    }

    const apiKey = asNonEmptyString(raw.apiKey);
    if (!apiKey) {
        throw new GiphyRequestError('not_configured', 'GIPHY is not configured.');
    }

    return {
        provider: asNonEmptyString(raw.provider) ?? DEFAULT_PROVIDER,
        apiKey,
        rating: asNonEmptyString(raw.rating) ?? DEFAULT_RATING,
        language: asNonEmptyString(raw.language) ?? DEFAULT_LANGUAGE,
        previewRendition: asNonEmptyString(raw.previewRendition) ?? DEFAULT_PREVIEW_RENDITION,
        postRendition: asNonEmptyString(raw.postRendition) ?? DEFAULT_POST_RENDITION,
        clickBehavior: asNonEmptyString(raw.clickBehavior) ?? DEFAULT_CLICK_BEHAVIOR,
    };
}

// Cover both the initial connection and reading the response body. A timeout
// should show a retry, while closing the picker should silently cancel.
async function withTimeout<T>(signal: AbortSignal | undefined, request: (current: AbortSignal) => Promise<T>): Promise<T> {
    const controller = new AbortController();
    const abort = () => controller.abort();
    if (signal?.aborted) {
        abort();
    }
    signal?.addEventListener('abort', abort);
    const timer = window.setTimeout(abort, 15000);
    try {
        return await request(controller.signal);
    } catch (error) {
        if (controller.signal.aborted && !signal?.aborted) {
            throw new GiphyRequestError('network', 'Request timed out.');
        }
        throw error;
    } finally {
        window.clearTimeout(timer);
        signal?.removeEventListener('abort', abort);
    }
}

export function fetchPickerConfig(signal?: AbortSignal): Promise<PickerConfig> {
    return withTimeout(signal, requestPickerConfig);
}

async function requestPickerConfig(signal: AbortSignal): Promise<PickerConfig> {
    let response: Response;
    try {
        response = await fetch(CONFIG_URL, {
            method: 'GET',
            signal,
            credentials: 'same-origin',
            headers: {Accept: 'application/json'},
        });
    } catch (error) {
        if (isAbortError(error)) {
            throw error;
        }
        throw new GiphyRequestError('network', 'Could not reach the plugin configuration endpoint.');
    }

    let body: unknown;
    try {
        body = await response.json();
    } catch (error) {
        if (isAbortError(error)) {
            throw error;
        }
        body = null;
    }

    if (response.status === 503) {
        const errorCode = isRecord(body) ? body.error : undefined;
        if (errorCode === 'not_configured') {
            throw new GiphyRequestError('not_configured', 'GIPHY is not configured.', 503);
        }
        throw new GiphyRequestError('upstream', 'GIPHY is unavailable.', 503);
    }

    if (!response.ok) {
        throw new GiphyRequestError('upstream', `GIPHY configuration request failed (${response.status}).`, response.status);
    }

    return normalizePickerConfig(body);
}

function buildGiphyUrl(config: PickerConfig, query: string, offset: number, limit: number): string {
    const trimmedQuery = query.trim();
    const endpoint = trimmedQuery === '' ? 'trending' : 'search';
    const params = new URLSearchParams();
    params.set('api_key', config.apiKey);
    if (trimmedQuery !== '') {
        params.set('q', trimmedQuery);
    }
    params.set('limit', String(limit));
    params.set('offset', String(offset));
    const rating = config.rating.trim();
    if (rating !== '' && rating.toLowerCase() !== 'none') {
        params.set('rating', rating);
    }
    const language = config.language.trim();
    if (language !== '') {
        params.set('lang', language);
    }
    return `${GIPHY_BASE_URL}/${endpoint}?${params.toString()}`;
}

export function fetchGifs(params: FetchGifsParams): Promise<GifPage> {
    return withTimeout(params.signal, (signal) => requestGifs({...params, signal}));
}

async function requestGifs({config, query, offset, limit = PAGE_LIMIT, signal}: FetchGifsParams): Promise<GifPage> {
    if (!config.apiKey.trim()) {
        throw new GiphyRequestError('not_configured', 'GIPHY is not configured.');
    }

    const safeOffset = Number.isFinite(offset) && offset > 0 ? Math.floor(offset) : 0;
    const safeLimit = Number.isFinite(limit) && limit > 0 ? Math.floor(limit) : PAGE_LIMIT;
    const url = buildGiphyUrl(config, query, safeOffset, safeLimit);

    let response: Response;
    try {
        response = await fetch(url, {
            method: 'GET',
            signal,
            headers: {Accept: 'application/json'},
        });
    } catch (error) {
        if (isAbortError(error)) {
            throw error;
        }
        throw new GiphyRequestError('network', 'Could not reach GIPHY.');
    }

    if (response.status === 429) {
        throw new GiphyRequestError('rate_limited', 'GIPHY rate limit reached.', 429);
    }

    if (!response.ok) {
        throw new GiphyRequestError('upstream', `GIPHY request failed (${response.status}).`, response.status);
    }

    let payload: unknown;
    try {
        payload = await response.json();
    } catch (error) {
        if (isAbortError(error)) {
            throw error;
        }
        throw new GiphyRequestError('invalid_response', 'GIPHY returned an invalid response.');
    }

    if (!isRecord(payload) || !Array.isArray(payload.data)) {
        throw new GiphyRequestError('invalid_response', 'GIPHY returned an invalid response.');
    }

    const items: GifItem[] = [];
    for (const rawItem of payload.data) {
        const mapped = mapGifItem(rawItem, config);
        if (mapped) {
            items.push(mapped);
        }
    }

    const rawCount = payload.data.length;
    const pagination = isRecord(payload.pagination) ? payload.pagination : undefined;
    const totalCount = parseNonNegativeInteger(pagination?.total_count);
    const nextOffset = safeOffset + rawCount;
    const hasMore = rawCount > 0 && (totalCount === undefined ? rawCount >= safeLimit : nextOffset < totalCount);

    return {items, hasMore, nextOffset};
}
