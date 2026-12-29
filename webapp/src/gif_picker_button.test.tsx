import {act, fireEvent, screen} from '@testing-library/react';

import GifPickerButton from './gif_picker_button';
import type {PostEditorActionProps} from './gif_picker_button';

import {flushMicrotasks, jsonResponse, renderWithIntl} from '../tests/test_helpers';

const configBody = {
    provider: 'giphy',
    apiKey: 'test-key',
    rating: 'g',
    language: 'en',
    previewRendition: 'fixed_width_small',
    postRendition: 'downsized_large',
    clickBehavior: 'insert',
};

const originalFetch = global.fetch;
let fetchMock: jest.Mock;

function rawGif(id: string, title: string) {
    return {
        id,
        title,
        images: {
            fixed_width_small: {url: `https://media.giphy.com/media/${id}/small.gif`, width: '100', height: '100'},
            downsized_large: {url: `https://media.giphy.com/media/${id}/large.gif`},
            original: {width: '480', height: '270'},
        },
    };
}

function pageResponse(items: unknown[], totalCount = items.length): Response {
    return jsonResponse({
        data: items,
        pagination: {total_count: totalCount, count: items.length, offset: 0},
    });
}

type UrlResponder = (url: URL) => Response | Promise<Response>;

function mockApi(handlers: {config?: UrlResponder; trending?: UrlResponder; search?: UrlResponder} = {}) {
    const configHandler = handlers.config ?? (() => jsonResponse(configBody));
    const trendingHandler = handlers.trending ?? (() => pageResponse([]));
    const searchHandler = handlers.search ?? (() => pageResponse([]));

    fetchMock.mockImplementation(async (input: unknown) => {
        const url = new URL(String(input), 'http://localhost');
        if (url.pathname.endsWith('/api/config')) {
            return configHandler(url);
        }
        if (url.pathname.endsWith('/gifs/trending')) {
            return trendingHandler(url);
        }
        if (url.pathname.endsWith('/gifs/search')) {
            return searchHandler(url);
        }
        throw new Error(`Unexpected URL path ${url.pathname}`);
    });
    global.fetch = fetchMock as unknown as typeof fetch;
}

function calledUrls(): URL[] {
    return fetchMock.mock.calls.map((call) => new URL(String(call[0]), 'http://localhost'));
}

function callsForPath(suffix: string): URL[] {
    return calledUrls().filter((url) => url.pathname.endsWith(suffix));
}

function renderPicker(overrides: Partial<PostEditorActionProps> = {}) {
    const updateText = jest.fn();
    const props: PostEditorActionProps = {
        draft: {message: ''},
        getSelectedText: () => ({start: 0, end: 0}),
        updateText,
        ...overrides,
    };
    const result = renderWithIntl(<GifPickerButton {...props}/>);
    return {...result, updateText};
}

function getButton(): HTMLElement {
    return screen.getByRole('button', {name: 'Open GIF picker'});
}

beforeEach(() => {
    fetchMock = jest.fn();
});

afterEach(() => {
    jest.useRealTimers();
    global.fetch = originalFetch;
});

describe('GifPickerButton', () => {
    test('opens the panel, fetches config and trending GIFs, focuses search, and shows attribution', async () => {
        mockApi({
            trending: () => pageResponse([rawGif('trend-1', 'Trending Cat')]),
        });
        renderPicker();
        const button = getButton();
        expect(button).toHaveAttribute('aria-expanded', 'false');

        fireEvent.click(button);

        const dialog = await screen.findByRole('dialog', {name: 'GIF picker'});
        expect(dialog).toBeInTheDocument();
        const input = screen.getByPlaceholderText('Search GIPHY');
        expect(input).toHaveValue('');
        expect(input).toHaveFocus();
        expect(button).toHaveAttribute('aria-expanded', 'true');
        expect(button.className).toContain('gif-picker-button--active');

        const item = await screen.findByRole('button', {name: 'Select Trending Cat'});
        expect(item).toBeInTheDocument();
        expect(screen.getByAltText('Trending Cat')).toHaveAttribute('src', 'https://media.giphy.com/media/trend-1/small.gif');

        const attribution = screen.getByAltText('Powered by GIPHY');
        expect(attribution).toHaveAttribute('src', '/plugins/mattermost-gif-picker/public/powered-by-giphy.png');

        const urls = calledUrls();
        expect(urls[0].pathname).toBe('/plugins/mattermost-gif-picker/api/config');
        expect(callsForPath('/gifs/trending')).toHaveLength(1);
        expect(callsForPath('/gifs/search')).toHaveLength(0);
    });

    test('shows loading skeletons while configuration is pending', async () => {
        let resolveConfig: ((response: Response) => void) | undefined;
        const configPromise = new Promise<Response>((resolve) => {
            resolveConfig = resolve;
        });
        mockApi({
            config: () => configPromise,
            trending: () => pageResponse([rawGif('load-1', 'Loaded Cat')]),
        });
        renderPicker();

        fireEvent.click(getButton());

        expect(screen.getByRole('dialog', {name: 'GIF picker'})).toBeInTheDocument();
        expect(screen.getByText('Loading GIFs')).toBeInTheDocument();
        expect(document.querySelectorAll('.gif-picker-panel__skeleton')).toHaveLength(9);

        await act(async () => {
            resolveConfig?.(jsonResponse(configBody));
            await flushMicrotasks();
        });

        expect(await screen.findByRole('button', {name: 'Select Loaded Cat'})).toBeInTheDocument();
    });

    test('debounces search input before requesting matching GIFs', async () => {
        mockApi({
            trending: () => pageResponse([rawGif('trend-1', 'Trending Cat')]),
            search: (url) => pageResponse([rawGif('search-1', `Search ${url.searchParams.get('q')}`)]),
        });
        renderPicker();
        fireEvent.click(getButton());
        await screen.findByRole('button', {name: 'Select Trending Cat'});

        jest.useFakeTimers();
        const input = screen.getByPlaceholderText('Search GIPHY');
        fireEvent.change(input, {target: {value: 'cats'}});

        expect(callsForPath('/gifs/search')).toHaveLength(0);
        act(() => {
            jest.advanceTimersByTime(349);
        });
        expect(callsForPath('/gifs/search')).toHaveLength(0);

        await act(async () => {
            jest.advanceTimersByTime(1);
            await flushMicrotasks();
        });

        const searchUrls = callsForPath('/gifs/search');
        expect(searchUrls).toHaveLength(1);
        expect(searchUrls[0].searchParams.get('q')).toBe('cats');
        expect(searchUrls[0].searchParams.get('offset')).toBe('0');
        expect(screen.getByRole('button', {name: 'Select Search cats'})).toBeInTheDocument();
        expect(screen.getByAltText('Search cats')).toBeInTheDocument();
    });

    test('advances by the raw count when a partial page has more results', async () => {
        mockApi({
            trending: (url) => {
                const offset = Number(url.searchParams.get('offset'));
                if (offset === 0) {
                    return pageResponse([rawGif('page-1', 'Page One Cat')], 2);
                }
                if (offset === 1) {
                    return pageResponse([rawGif('page-2', 'Page Two Cat')], 2);
                }
                return pageResponse([], 0);
            },
        });
        renderPicker();
        fireEvent.click(getButton());
        await screen.findByRole('button', {name: 'Select Page One Cat'});

        const body = screen.getByRole('dialog', {name: 'GIF picker'}).querySelector('.gif-picker-panel__body') as HTMLElement;
        expect(body).not.toBeNull();
        Object.defineProperty(body, 'scrollHeight', {value: 1000, configurable: true});
        Object.defineProperty(body, 'clientHeight', {value: 500, configurable: true});
        Object.defineProperty(body, 'scrollTop', {value: 0, writable: true, configurable: true});

        body.scrollTop = 0;
        fireEvent.scroll(body);
        expect(callsForPath('/gifs/trending')).toHaveLength(1);

        body.scrollTop = 450;
        await act(async () => {
            fireEvent.scroll(body);
            await flushMicrotasks();
        });

        expect(await screen.findByRole('button', {name: 'Select Page Two Cat'})).toBeInTheDocument();
        const trendingUrls = callsForPath('/gifs/trending');
        expect(trendingUrls).toHaveLength(2);
        expect(trendingUrls[1].searchParams.get('offset')).toBe('1');
        expect(screen.getByRole('button', {name: 'Select Page One Cat'})).toBeInTheDocument();
    });

    test('supports arrow-key navigation and Escape restores focus to the button', async () => {
        const titles = ['Cat 1', 'Cat 2', 'Cat 3', 'Cat 4', 'Cat 5', 'Cat 6'];
        mockApi({
            trending: () => pageResponse(titles.map((title, index) => rawGif(`key-${index}`, title))),
        });
        renderPicker();
        fireEvent.click(getButton());
        await screen.findByRole('button', {name: 'Select Cat 6'});

        const input = screen.getByPlaceholderText('Search GIPHY');
        const item1 = screen.getByRole('button', {name: 'Select Cat 1'});
        const item2 = screen.getByRole('button', {name: 'Select Cat 2'});
        const item5 = screen.getByRole('button', {name: 'Select Cat 5'});

        fireEvent.keyDown(input, {key: 'ArrowDown'});
        expect(item1).toHaveFocus();
        fireEvent.keyDown(item1, {key: 'ArrowRight'});
        expect(item2).toHaveFocus();
        fireEvent.keyDown(item2, {key: 'ArrowDown'});
        expect(item5).toHaveFocus();
        fireEvent.keyDown(item5, {key: 'ArrowUp'});
        expect(item2).toHaveFocus();
        fireEvent.keyDown(item2, {key: 'ArrowLeft'});
        expect(item1).toHaveFocus();
        fireEvent.keyDown(item1, {key: 'ArrowUp'});
        expect(input).toHaveFocus();
        fireEvent.keyDown(input, {key: 'ArrowDown'});
        expect(item1).toHaveFocus();

        fireEvent.keyDown(item1, {key: 'Escape'});
        expect(screen.queryByRole('dialog', {name: 'GIF picker'})).not.toBeInTheDocument();
        expect(getButton()).toHaveFocus();
    });

    test('closes when clicking outside the panel', async () => {
        mockApi({
            trending: () => pageResponse([rawGif('outside-1', 'Outside Cat')]),
        });
        renderPicker();
        fireEvent.click(getButton());
        await screen.findByRole('button', {name: 'Select Outside Cat'});

        fireEvent.mouseDown(document.body);

        expect(screen.queryByRole('dialog', {name: 'GIF picker'})).not.toBeInTheDocument();
    });

    test('inserts sanitized GIF Markdown at the selection and closes the panel', async () => {
        mockApi({
            trending: () => pageResponse([rawGif('insert-1', 'Bad [Title]\nHere')]),
        });
        const {updateText} = renderPicker({
            draft: {message: 'hello world'},
            getSelectedText: () => ({start: 5, end: 5}),
        });
        fireEvent.click(getButton());

        const item = await screen.findByRole('button', {name: 'Select Bad (Title) Here'});
        expect(screen.getByAltText('Bad (Title) Here')).toBeInTheDocument();

        fireEvent.click(item);

        expect(updateText).toHaveBeenCalledTimes(1);
        expect(updateText).toHaveBeenCalledWith(
            'hello ![Bad (Title) Here](https://media.giphy.com/media/insert-1/large.gif) world',
        );
        expect(screen.queryByRole('dialog', {name: 'GIF picker'})).not.toBeInTheDocument();
    });

    test('selects a GIF with Enter and appends when selection data is unavailable', async () => {
        mockApi({
            trending: () => pageResponse([rawGif('enter-1', 'Enter Cat')]),
        });
        const {updateText} = renderPicker({
            draft: {message: 'hello'},
            getSelectedText: () => undefined,
        });
        fireEvent.click(getButton());
        await screen.findByRole('button', {name: 'Select Enter Cat'});

        const input = screen.getByPlaceholderText('Search GIPHY');
        const item = screen.getByRole('button', {name: 'Select Enter Cat'});
        fireEvent.keyDown(input, {key: 'ArrowDown'});
        expect(item).toHaveFocus();
        fireEvent.keyDown(item, {key: 'Enter'});

        expect(updateText).toHaveBeenCalledWith(
            'hello ![Enter Cat](https://media.giphy.com/media/enter-1/large.gif)',
        );
        expect(screen.queryByRole('dialog', {name: 'GIF picker'})).not.toBeInTheDocument();
    });

    test('shows an error state and retries loading GIFs', async () => {
        let shouldFail = true;
        mockApi({
            trending: () => {
                if (shouldFail) {
                    shouldFail = false;
                    return Promise.reject(new TypeError('Failed to fetch'));
                }
                return pageResponse([rawGif('retry-1', 'Retry Cat')]);
            },
        });
        renderPicker();
        fireEvent.click(getButton());

        expect(await screen.findByText("Couldn't load GIFs.")).toBeInTheDocument();
        expect(screen.getByAltText('Powered by GIPHY')).toBeInTheDocument();

        fireEvent.click(screen.getByRole('button', {name: 'Try again'}));

        expect(await screen.findByRole('button', {name: 'Select Retry Cat'})).toBeInTheDocument();
        expect(callsForPath('/gifs/trending')).toHaveLength(2);
    });

    test('shows a rate-limit state and allows retrying', async () => {
        let rateLimited = true;
        mockApi({
            trending: () => {
                if (rateLimited) {
                    rateLimited = false;
                    return jsonResponse({}, 429);
                }
                return pageResponse([rawGif('rate-1', 'After Limit Cat')]);
            },
        });
        renderPicker();
        fireEvent.click(getButton());

        expect(await screen.findByText('GIPHY rate limit reached. Try again in a moment.')).toBeInTheDocument();

        fireEvent.click(screen.getByRole('button', {name: 'Try again'}));

        expect(await screen.findByRole('button', {name: 'Select After Limit Cat'})).toBeInTheDocument();
    });

    test('shows an empty state with attribution when no GIFs are returned', async () => {
        mockApi({
            trending: () => pageResponse([]),
        });
        renderPicker();
        fireEvent.click(getButton());

        expect(await screen.findByText('No GIFs found')).toBeInTheDocument();
        expect(screen.getByAltText('Powered by GIPHY')).toBeInTheDocument();
    });

    test('shows configuration errors and retries configuration loading', async () => {
        let shouldFail = true;
        mockApi({
            config: () => {
                if (shouldFail) {
                    shouldFail = false;
                    return jsonResponse({error: 'not_configured'}, 503);
                }
                return jsonResponse(configBody);
            },
            trending: () => pageResponse([rawGif('config-1', 'Configured Cat')]),
        });
        renderPicker();
        fireEvent.click(getButton());

        expect(await screen.findByText('GIPHY is not configured. Ask a Mattermost administrator to add the API key.')).toBeInTheDocument();

        fireEvent.click(screen.getByRole('button', {name: 'Try again'}));

        expect(await screen.findByRole('button', {name: 'Select Configured Cat'})).toBeInTheDocument();
    });
});

test('reopening uses current settings and stops searching when the key is cleared', async () => {
    let rating = 'pg';
    mockApi({
        config: () => (rating ? jsonResponse({...configBody, rating}) : jsonResponse({error: 'not_configured'}, 503)),
        trending: () => pageResponse([rawGif('cat', 'Cat')]),
    });
    renderPicker();
    const openAndClose = async () => {
        fireEvent.click(getButton());
        await screen.findByRole('button', {name: 'Select Cat'});
        fireEvent.click(getButton());
    };
    await openAndClose();
    rating = 'g';
    await openAndClose();
    rating = '';
    fireEvent.click(getButton());
    await screen.findByText(/GIPHY is not configured/);
    expect(callsForPath('/api/config')).toHaveLength(3);
    expect(callsForPath('/gifs/trending').map((url) => url.searchParams.get('rating'))).toEqual(['pg', 'g']);
});

test('closing cancels pending configuration and ignores a late response after reopening', async () => {
    let resolveFirst!: (response: Response) => void;
    const pending = new Promise<Response>((resolve) => {
        resolveFirst = resolve;
    });
    mockApi({config: () => pending});
    renderPicker();
    fireEvent.click(getButton());
    const signal = fetchMock.mock.calls[0][1].signal;
    fireEvent.click(getButton());
    expect(signal.aborted).toBe(true);
    mockApi({config: () => jsonResponse({...configBody, rating: 'pg'})});
    fireEvent.click(getButton());
    await screen.findByText('No GIFs found');
    await act(async () => {
        resolveFirst(jsonResponse(configBody));
    });
    expect(callsForPath('/gifs/trending').map((url) => url.searchParams.get('rating'))).toEqual(['pg']);
});

test('filtered pages still offer pagination and empty responses stop it', async () => {
    mockApi({
        trending: (url) => {
            switch (url.searchParams.get('offset')) {
            case '0':
                return pageResponse([{}, {}], 50);
            case '2':
                return pageResponse([rawGif('usable', 'Usable')], 50);
            default:
                return pageResponse([], 50);
            }
        },
    });
    renderPicker();
    fireEvent.click(getButton());
    fireEvent.click(await screen.findByRole('button', {name: 'Load more'}));
    await screen.findByRole('button', {name: 'Select Usable'});
    await act(async () => {
        fireEvent.click(screen.getByRole('button', {name: 'Load more'}));
    });
    expect(screen.queryByRole('button', {name: 'Load more'})).toBeNull();
    expect(callsForPath('/gifs/trending').map((url) => url.searchParams.get('offset'))).toEqual(['0', '2', '3']);
});

test('scrolling inside the panel leaves the anchor alone and waits for explicit retry after 429', async () => {
    let rateLimited = true;
    mockApi({
        trending: (url) => {
            if (url.searchParams.get('offset') === '0') {
                return pageResponse(Array.from({length: 24}, (_, i) => rawGif(String(i), 'Cat ' + i)), 25);
            }
            return rateLimited ? jsonResponse({}, 429) : pageResponse([rawGif('last', 'Last')], 25);
        },
    });
    renderPicker();
    const button = getButton();
    fireEvent.click(button);
    await screen.findByRole('button', {name: 'Select Cat 0'});
    const anchor = jest.spyOn(button, 'getBoundingClientRect');
    const body = screen.getByRole('dialog').querySelector('.gif-picker-panel__body')!;
    fireEvent.scroll(body);
    await screen.findByRole('alert');
    rateLimited = false;
    fireEvent.scroll(body);
    fireEvent.scroll(body);
    await act(async () => {
        await new Promise((resolve) => window.requestAnimationFrame(resolve));
    });
    expect(anchor).not.toHaveBeenCalled();
    anchor.mockRestore();
    expect(callsForPath('/gifs/trending')).toHaveLength(2);
    fireEvent.click(screen.getByRole('button', {name: 'Try again'}));
    await screen.findByRole('button', {name: 'Select Last'});
    expect(callsForPath('/gifs/trending').map((url) => url.searchParams.get('offset'))).toEqual(['0', '24', '24']);
});

test('KLIPY shows its own branding and inserts the unmodified post URL', async () => {
    const postUrl = 'https://static.klipy.com/cat.gif?x=1&y=2';
    const file = {hd: {gif: {url: postUrl}}, sm: {gif: {url: 'https://static.klipy.com/small.gif'}}};
    mockApi({
        config: () => jsonResponse({...configBody, provider: 'klipy', rating: 'high'}),
        trending: () => jsonResponse({result: true, data: {data: [{id: 42, title: 'Cat', file}], has_next: false}}),
    });
    const {updateText} = renderPicker();
    fireEvent.click(getButton());
    const result = await screen.findByRole('button', {name: 'Select Cat'});
    expect(screen.getByPlaceholderText('Search KLIPY')).toBeInTheDocument();
    expect(screen.getByText('Powered by KLIPY')).toBeInTheDocument();
    expect(screen.queryByAltText('Powered by GIPHY')).toBeNull();
    fireEvent.click(result);
    expect(updateText).toHaveBeenCalledWith(`![Cat](${postUrl})`);
});

test('missing KLIPY key reports the selected provider without a GIPHY request', async () => {
    mockApi({config: () => jsonResponse({error: 'not_configured', provider: 'klipy'}, 503)});
    renderPicker();
    fireEvent.click(getButton());
    await screen.findByText(/KLIPY is not configured/);
    expect(fetchMock).toHaveBeenCalledTimes(1);
});
