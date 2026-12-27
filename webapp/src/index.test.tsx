import {act, fireEvent, screen} from '@testing-library/react';
import type {ComponentType} from 'react';

import type {PostEditorActionProps} from './gif_picker_button';

import {jsonResponse, renderWithIntl} from '../tests/test_helpers';

import Plugin, {createSlashCommandWillBePostedHook, parseGifCommand} from './index';
import type {PluginRegistry, SlashCommandArgs, SlashCommandHookResult} from './index';

type SlashHook = (message: string, args: SlashCommandArgs) => SlashCommandHookResult | Promise<SlashCommandHookResult>;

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

function createTestRegistry() {
    let component: ComponentType<PostEditorActionProps> | undefined;
    let hook: SlashHook | undefined;
    const unregisterComponent = jest.fn();
    const registry: PluginRegistry = {
        registerPostEditorActionComponent: jest.fn((value: ComponentType<PostEditorActionProps>) => {
            component = value;
            return 'component-id';
        }),
        registerSlashCommandWillBePostedHook: jest.fn((value: SlashHook) => {
            hook = value;
            return 'hook-id';
        }),
        unregisterComponent,
    };
    return {
        registry,
        getComponent: () => component,
        getHook: () => hook,
        unregisterComponent,
    };
}

function createFetchMock() {
    return jest.fn(async (input: unknown) => {
        const url = new URL(String(input), 'http://localhost');
        if (url.pathname.endsWith('/api/config')) {
            return jsonResponse(configBody);
        }
        if (url.pathname.endsWith('/gifs/search')) {
            return jsonResponse({
                data: [{
                    id: 'slash-1',
                    title: 'Slash Cat',
                    images: {
                        fixed_width_small: {url: 'https://media.giphy.com/slash-small.gif', width: '100', height: '100'},
                        downsized_large: {url: 'https://media.giphy.com/slash-large.gif'},
                        original: {width: '480', height: '270'},
                    },
                }],
                pagination: {total_count: 1, count: 1, offset: 0},
            });
        }
        if (url.pathname.endsWith('/gifs/trending')) {
            return jsonResponse({data: [], pagination: {total_count: 0, count: 0, offset: 0}});
        }
        throw new Error(`Unexpected URL path ${url.pathname}`);
    });
}

afterEach(() => {
    global.fetch = originalFetch;
    Reflect.deleteProperty(window, 'registerPlugin');
});

test('registers the composer action component and slash command hook and unregisters them', () => {
    const {registry, getComponent, getHook, unregisterComponent} = createTestRegistry();
    const plugin = new Plugin();

    plugin.initialize(registry, {});

    expect(registry.registerPostEditorActionComponent).toHaveBeenCalledTimes(1);
    expect(registry.registerSlashCommandWillBePostedHook).toHaveBeenCalledTimes(1);
    expect(typeof getComponent()).toBe('function');
    expect(typeof getHook()).toBe('function');

    plugin.uninitialize();

    expect(unregisterComponent).toHaveBeenCalledWith('component-id');
    expect(unregisterComponent).toHaveBeenCalledWith('hook-id');
});

test('registers itself with the plugin id from the manifest', () => {
    const registerPlugin = jest.fn();
    window.registerPlugin = registerPlugin;

    jest.isolateModules(() => {
        require('./index');
    });

    expect(registerPlugin).toHaveBeenCalledTimes(1);
    expect(registerPlugin.mock.calls[0][0]).toBe('mattermost-gif-picker');
});

test('parses /gif commands with optional queries and ignores other inputs', () => {
    expect(parseGifCommand('/gif')).toEqual({isGifCommand: true, query: ''});
    expect(parseGifCommand('/gif cats and dogs')).toEqual({isGifCommand: true, query: 'cats and dogs'});
    expect(parseGifCommand('/gif   ')).toEqual({isGifCommand: true, query: ''});
    expect(parseGifCommand('/giffoo')).toEqual({isGifCommand: false, query: ''});
    expect(parseGifCommand('/help gif')).toEqual({isGifCommand: false, query: ''});
    expect(parseGifCommand('gif cats')).toEqual({isGifCommand: false, query: ''});
});

test('passes unrelated commands and messages through unchanged', async () => {
    const {registry, getHook} = createTestRegistry();
    new Plugin().initialize(registry, {});
    const hook = getHook();
    if (!hook) {
        throw new Error('Slash command hook was not registered');
    }

    const args = {channel_id: 'channel-1'};
    await expect(Promise.resolve(hook('/help gif', args))).resolves.toEqual({message: '/help gif', args});
    await expect(Promise.resolve(hook('/giffoo cats', args))).resolves.toEqual({message: '/giffoo cats', args});
    await expect(Promise.resolve(hook('hello world', args))).resolves.toEqual({message: 'hello world', args});
});

test('intercepts /gif with a query, suppresses the command, and opens the prefilled panel', async () => {
    const fetchMock = createFetchMock();
    global.fetch = fetchMock as unknown as typeof fetch;

    const {registry, getComponent, getHook} = createTestRegistry();
    const plugin = new Plugin();
    plugin.initialize(registry, {});
    const Component = getComponent();
    const hook = getHook();
    if (!Component || !hook) {
        throw new Error('Plugin hooks were not registered');
    }

    const view = renderWithIntl(
        <Component
            draft={{message: ''}}
            updateText={jest.fn()}
        />,
    );

    let result: unknown;
    await act(async () => {
        result = await hook('/gif cats', {channel_id: 'channel-1'});
    });

    expect(result).toEqual({});
    expect(screen.getByRole('dialog', {name: 'GIF picker'})).toBeInTheDocument();
    expect(screen.getByPlaceholderText('Search GIPHY')).toHaveValue('cats');
    expect(await screen.findByRole('button', {name: 'Select Slash Cat'})).toBeInTheDocument();

    const requestedUrls = fetchMock.mock.calls.map((call) => new URL(String(call[0]), 'http://localhost'));
    expect(requestedUrls.some((url) => url.pathname.endsWith('/gifs/search') && url.searchParams.get('q') === 'cats')).toBe(true);
    expect(requestedUrls.some((url) => url.pathname.endsWith('/gifs/trending'))).toBe(false);

    view.unmount();
});

test.each([true, false])('routes to a thread with draft IDs available = %s', async (withIDs) => {
    global.fetch = createFetchMock() as unknown as typeof fetch;
    const channel = jest.fn();
    const thread = jest.fn();
    const {registry, getComponent} = createTestRegistry();
    new Plugin().initialize(registry, {});
    const Component = getComponent()!;
    const hook = createSlashCommandWillBePostedHook();
    const channelDraft = withIDs ? {channel_id: 'c', root_id: '', message: ''} : {message: ''};
    const threadDraft = withIDs ? {channel_id: 'c', root_id: 't', message: ''} : {message: ''};
    renderWithIntl(
        <div>
            <textarea aria-label='channel'/>
            <Component
                draft={channelDraft}
                updateText={channel}
            />
        </div>,
    );
    screen.getByLabelText('channel').focus();
    renderWithIntl(
        <div>
            <textarea
                aria-label='thread'
                ref={(element) => element?.focus()}
            />
            <Component
                draft={threadDraft}
                updateText={thread}
            />
        </div>,
    );
    expect(screen.getByLabelText('thread')).toHaveFocus();
    if (withIDs) {
        // Explicit command context wins even if the last focus event was elsewhere.
        screen.getByLabelText('channel').focus();
        const args = {channel_id: 'elsewhere', root_id: 't'};
        expect(hook('/gif cats', args)).toEqual({message: '/gif cats', args});
    }
    act(() => {
        expect(hook('/gif cats', {channel_id: 'c', root_id: 't'})).toEqual({});
    });
    fireEvent.click(await screen.findByRole('button', {name: 'Select Slash Cat'}));
    expect(thread).toHaveBeenCalledTimes(1);
    expect(channel).not.toHaveBeenCalled();
});
