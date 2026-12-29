import {fetchGifs, fetchPickerConfig, GifRequestError, sanitizeTitle} from './provider';
import type {PickerConfig} from './provider';

import {jsonResponse} from '../tests/test_helpers';

const baseConfig: PickerConfig = {
    provider: 'giphy',
    apiKey: 'test-key',
    rating: 'g',
    language: 'en',
    previewRendition: 'fixed_width_small',
    postRendition: 'downsized_large',
    clickBehavior: 'insert',
};

function rawGif(overrides: Record<string, unknown> = {}) {
    return {
        id: 'gif-1',
        title: 'Cat',
        images: {
            fixed_width_small: {url: 'https://media.giphy.com/cat-small.gif', width: '100', height: '80'},
            downsized_large: {url: 'https://media.giphy.com/cat-large.gif'},
            original: {width: '480', height: '270'},
        },
        ...overrides,
    };
}

const originalFetch = global.fetch;
let fetchMock: jest.Mock;

beforeEach(() => {
    fetchMock = jest.fn();
    global.fetch = fetchMock as unknown as typeof fetch;
});

afterEach(() => {
    global.fetch = originalFetch;
});

describe('fetchPickerConfig', () => {
    test('fetches and normalizes config from the plugin endpoint', async () => {
        fetchMock.mockResolvedValue(jsonResponse({
            provider: 'giphy',
            apiKey: 'test-key',
            rating: 'pg',
            language: 'fr',
            previewRendition: 'fixed_width',
            postRendition: 'downsized',
            clickBehavior: 'insert',
        }));

        const result = await fetchPickerConfig();

        expect(fetchMock).toHaveBeenCalledTimes(1);
        expect(fetchMock.mock.calls[0][0]).toBe('/plugins/mattermost-gif-picker/api/config');
        expect(result).toEqual({
            provider: 'giphy',
            apiKey: 'test-key',
            rating: 'pg',
            language: 'fr',
            previewRendition: 'fixed_width',
            postRendition: 'downsized',
            clickBehavior: 'insert',
        });
    });

    test('maps 503 not_configured responses to a not_configured error', async () => {
        fetchMock.mockResolvedValue(jsonResponse({error: 'not_configured'}, 503));

        await expect(fetchPickerConfig()).rejects.toMatchObject({
            kind: 'not_configured',
            status: 503,
        });
    });

    test('maps config endpoint failures and network errors to request errors', async () => {
        fetchMock.mockResolvedValueOnce(jsonResponse({error: 'boom'}, 500));
        const upstreamError = fetchPickerConfig();
        await expect(upstreamError).rejects.toBeInstanceOf(GifRequestError);
        await expect(upstreamError).rejects.toMatchObject({kind: 'upstream', status: 500});

        fetchMock.mockRejectedValueOnce(new TypeError('Failed to fetch'));
        await expect(fetchPickerConfig()).rejects.toMatchObject({kind: 'network'});
    });
});

describe('fetchGifs', () => {
    test('requests trending for an empty query, maps items, and drops incomplete entries', async () => {
        fetchMock.mockResolvedValue(jsonResponse({
            data: [
                rawGif({
                    title: '  Hello [World]\nTest  ',
                }),
                rawGif({
                    id: 'gif-2',
                    title: 'Missing preview',
                    images: {
                        fixed_width_small: {url: ''},
                        downsized_large: {url: 'https://media.giphy.com/post.gif'},
                    },
                }),
                rawGif({
                    id: 'gif-3',
                    title: 'Preview dimensions',
                    images: {
                        fixed_width_small: {url: 'https://media.giphy.com/small-3.gif', width: '200', height: '150'},
                        downsized_large: {url: 'https://media.giphy.com/large-3.gif'},
                        original: {width: '', height: 'not-a-number'},
                    },
                }),
                rawGif({
                    id: 'gif-4',
                    title: 'Invalid dimensions',
                    images: {
                        fixed_width_small: {url: 'https://media.giphy.com/small-4.gif', width: 'wide', height: ''},
                        downsized_large: {url: 'https://media.giphy.com/large-4.gif'},
                        original: {width: '', height: ''},
                    },
                }),
            ],
            pagination: {total_count: 100, count: 4, offset: 0},
        }));

        const page = await fetchGifs({config: baseConfig, query: '   ', offset: 0});

        const url = new URL(fetchMock.mock.calls[0][0] as string);
        expect(url.origin + url.pathname).toBe('https://api.giphy.com/v1/gifs/trending');
        expect(url.searchParams.get('api_key')).toBe('test-key');
        expect(url.searchParams.get('q')).toBeNull();
        expect(url.searchParams.get('limit')).toBe('24');
        expect(url.searchParams.get('offset')).toBe('0');
        expect(url.searchParams.get('rating')).toBe('g');
        expect(url.searchParams.get('lang')).toBe('en');

        expect(page.hasMore).toBe(true);
        expect(page.items).toEqual([
            {
                id: 'gif-1',
                title: 'Hello (World) Test',
                previewUrl: 'https://media.giphy.com/cat-small.gif',
                postUrl: 'https://media.giphy.com/cat-large.gif',
                width: 480,
                height: 270,
            },
            {
                id: 'gif-3',
                title: 'Preview dimensions',
                previewUrl: 'https://media.giphy.com/small-3.gif',
                postUrl: 'https://media.giphy.com/large-3.gif',
                width: 200,
                height: 150,
            },
            {
                id: 'gif-4',
                title: 'Invalid dimensions',
                previewUrl: 'https://media.giphy.com/small-4.gif',
                postUrl: 'https://media.giphy.com/large-4.gif',
                width: 0,
                height: 0,
            },
        ]);
    });

    test('requests search with query, offset, language, and omits rating when none', async () => {
        fetchMock.mockResolvedValue(jsonResponse({
            data: [rawGif()],
            pagination: {total_count: 25, count: 1, offset: 24},
        }));

        const page = await fetchGifs({
            config: {...baseConfig, rating: 'none', language: 'es'},
            query: '  cats  ',
            offset: 24,
            limit: 24,
        });

        const url = new URL(fetchMock.mock.calls[0][0] as string);
        expect(url.origin + url.pathname).toBe('https://api.giphy.com/v1/gifs/search');
        expect(url.searchParams.get('q')).toBe('cats');
        expect(url.searchParams.get('offset')).toBe('24');
        expect(url.searchParams.get('lang')).toBe('es');
        expect(url.searchParams.has('rating')).toBe(false);
        expect(page.hasMore).toBe(false);
    });

    test('treats a full page as having more results when pagination is absent', async () => {
        const data = Array.from({length: 24}, (_, index) => rawGif({id: `gif-${index}`}));
        fetchMock.mockResolvedValue(jsonResponse({data}));

        const page = await fetchGifs({config: baseConfig, query: '', offset: 0});

        expect(page.items).toHaveLength(24);
        expect(page.hasMore).toBe(true);
    });

    test('maps 429 responses to rate_limited and other failures to upstream or network errors', async () => {
        fetchMock.mockResolvedValueOnce(jsonResponse({}, 429));
        await expect(fetchGifs({config: baseConfig, query: 'cats', offset: 0})).rejects.toMatchObject({
            kind: 'rate_limited',
            status: 429,
        });

        fetchMock.mockResolvedValueOnce(jsonResponse({}, 500));
        await expect(fetchGifs({config: baseConfig, query: 'cats', offset: 0})).rejects.toMatchObject({
            kind: 'upstream',
            status: 500,
        });

        fetchMock.mockRejectedValueOnce(new TypeError('Failed to fetch'));
        await expect(fetchGifs({config: baseConfig, query: 'cats', offset: 0})).rejects.toMatchObject({
            kind: 'network',
        });
    });

    test('rejects missing API keys and invalid payloads', async () => {
        await expect(fetchGifs({
            config: {...baseConfig, apiKey: '   '},
            query: '',
            offset: 0,
        })).rejects.toMatchObject({kind: 'not_configured'});

        fetchMock.mockResolvedValueOnce(jsonResponse({unexpected: true}));
        await expect(fetchGifs({config: baseConfig, query: '', offset: 0})).rejects.toMatchObject({
            kind: 'invalid_response',
        });
    });
});

describe('sanitizeTitle', () => {
    test('sanitizes brackets and newlines and falls back to GIF', () => {
        expect(sanitizeTitle('  Hello\n[World]  ')).toBe('Hello (World)');
        expect(sanitizeTitle('')).toBe('GIF');
        expect(sanitizeTitle('   \n ')).toBe('GIF');
        expect(sanitizeTitle(undefined)).toBe('GIF');
    });
});

test('times out a stalled configuration fetch and allows retry', async () => {
    jest.useFakeTimers();
    try {
        fetchMock.mockImplementationOnce((url, {signal}) => new Promise((resolve, reject) => {
            signal.addEventListener('abort', () => reject(new DOMException('Aborted', 'AbortError')));
        }));
        const pending = fetchPickerConfig();
        jest.advanceTimersByTime(15000);
        await expect(pending).rejects.toMatchObject({kind: 'network'});
        fetchMock.mockResolvedValueOnce(jsonResponse(baseConfig));
        await expect(fetchPickerConfig()).resolves.toEqual(baseConfig);
        expect(jest.getTimerCount()).toBe(0);
    } finally {
        jest.useRealTimers();
    }
});

describe('KLIPY', () => {
    const config: PickerConfig = {...baseConfig, provider: 'klipy', apiKey: 'klipy-test', language: 'fr', rating: 'medium'};
    const gif = (size: string) => ({gif: {url: `https://static.klipy.com/${size}.gif?original=1&v=2`, width: 320, height: 200}});
    const item = {id: 8, title: 'Cat [GIF]', file: {hd: gif('hd'), md: gif('md'), sm: gif('sm')}};

    test('uses direct page-based requests and keeps provider order, duplicates and original URLs', async () => {
        fetchMock.mockResolvedValueOnce(jsonResponse({result: true, data: {data: [item, {...item, id: 2}, item], has_next: true}}));
        const first = await fetchGifs({config, query: ' cat & dog ', offset: 0});
        const url = new URL(fetchMock.mock.calls[0][0]);
        expect(url.origin + url.pathname).toBe('https://api.klipy.com/api/v1/klipy-test/gifs/search');
        expect(Object.fromEntries(url.searchParams)).toEqual({
            q: 'cat & dog', page: '1', per_page: '24', locale: 'fr_FR', format_filter: 'gif', content_filter: 'medium',
        });
        expect(first.items.map(({id}) => id)).toEqual(['8', '2', '8']);
        expect(first.items[0]).toMatchObject({title: 'Cat (GIF)', previewUrl: item.file.sm.gif.url, postUrl: item.file.hd.gif.url});
        expect(first.hasMore).toBe(true);
        fetchMock.mockResolvedValueOnce(jsonResponse({result: true, data: {data: [item], has_next: false}}));
        const second = await fetchGifs({config, query: 'cat & dog', offset: first.nextOffset});
        expect(new URL(fetchMock.mock.calls[1][0]).searchParams.get('page')).toBe('2');
        expect(second.hasMore).toBe(false);
    });

    test('supports trending, size options and rate limits', async () => {
        fetchMock.mockResolvedValueOnce(jsonResponse({result: true, data: {data: [item], has_next: false}}));
        const page = await fetchGifs({config: {...config, previewRendition: 'fixed_width', postRendition: 'downsized'}, query: '', offset: 0});
        const url = new URL(fetchMock.mock.calls[0][0]);
        expect(url.pathname).toBe('/api/v1/klipy-test/gifs/trending');
        expect(url.searchParams.has('q')).toBe(false);
        expect(page.items[0]).toMatchObject({previewUrl: item.file.md.gif.url, postUrl: item.file.md.gif.url});
        fetchMock.mockResolvedValueOnce(jsonResponse({}, 429));
        await expect(fetchGifs({config, query: '', offset: 0})).rejects.toMatchObject({kind: 'rate_limited'});
    });

    test('rejects unsupported pages and unknown providers', async () => {
        fetchMock.mockResolvedValueOnce(jsonResponse({result: true, data: {data: [item, {file: {}}]}}));
        await expect(fetchGifs({config, query: '', offset: 0})).rejects.toMatchObject({kind: 'invalid_response'});
        fetchMock.mockResolvedValueOnce(jsonResponse({...config, provider: 'unknown'}));
        await expect(fetchPickerConfig()).rejects.toMatchObject({kind: 'invalid_response'});
    });
});
