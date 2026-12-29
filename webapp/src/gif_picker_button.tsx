import {useCallback, useEffect, useRef, useState} from 'react';
import {useIntl} from 'react-intl';

import {PAGE_LIMIT, SEARCH_DEBOUNCE_MS} from './constants';
import {
    registerGifPickerOpenListener,
    setActiveGifPickerListener,
} from './events';
import type {ComposerContext} from './events';
import GifPickerPanel from './gif_picker_panel';
import type {ConfigStatus, GifStatus} from './gif_picker_panel';
import {buildGifInsertion} from './markdown';
import type {TextSelection} from './markdown';
import {
    fetchGifs,
    fetchPickerConfig,
    GifRequestError,
    isAbortError,
} from './provider';
import type {GifItem, PickerConfig} from './provider';

export type PostEditorDraft = ComposerContext & {
    message?: string;
};

export type PostEditorActionProps = {
    draft?: PostEditorDraft;
    getSelectedText?: () => TextSelection | null | undefined;
    updateText?: (message: string) => void;
};

type ConfigErrorKind = 'klipy_missing' | 'not_configured' | 'error';
type LoadMoreErrorKind = 'rate_limited' | 'not_configured' | 'error';

function findComposerTextbox(anchor: HTMLElement | null): HTMLTextAreaElement | null {
    let node = anchor?.parentElement ?? null;
    for (let depth = 0; depth < 10 && node; depth += 1) {
        const textareas = node.querySelectorAll('textarea');
        if (textareas.length > 1) {
            return null;
        }
        if (textareas.length === 1) {
            const textarea = textareas[0] as HTMLTextAreaElement;
            return textarea.disabled ? null : textarea;
        }
        node = node.parentElement;
    }
    return null;
}

function focusComposerTextbox(anchor: HTMLElement | null): void {
    findComposerTextbox(anchor)?.focus();
}

export default function GifPickerButton({draft, getSelectedText, updateText}: PostEditorActionProps) {
    const intl = useIntl();
    const buttonRef = useRef<HTMLButtonElement>(null);
    const listenerIdRef = useRef<number | null>(null);
    const mountedRef = useRef(true);
    const loadingMoreRef = useRef(false);
    const generationRef = useRef(0);
    const controllersRef = useRef<Set<AbortController>>(new Set());

    const [open, setOpen] = useState(false);
    const [query, setQuery] = useState('');
    const [activeQuery, setActiveQuery] = useState('');
    const [sessionId, setSessionId] = useState(0);
    const [retryNonce, setRetryNonce] = useState(0);
    const [config, setConfig] = useState<PickerConfig | null>(null);
    const [configStatus, setConfigStatus] = useState<ConfigStatus>('idle');
    const [configErrorKind, setConfigErrorKind] = useState<ConfigErrorKind | null>(null);
    const [status, setStatus] = useState<GifStatus>('idle');
    const [items, setItems] = useState<GifItem[]>([]);
    const [nextOffset, setNextOffset] = useState(0);
    const [hasMore, setHasMore] = useState(false);
    const [loadingMore, setLoadingMore] = useState(false);
    const [loadMoreErrorKind, setLoadMoreErrorKind] = useState<LoadMoreErrorKind | null>(null);

    const abortAllControllers = useCallback(() => {
        generationRef.current += 1;
        controllersRef.current.forEach((controller) => {
            controller.abort();
        });
        controllersRef.current.clear();
    }, []);

    const openWithQuery = useCallback((nextQuery: string) => {
        const trimmed = nextQuery.trim();
        abortAllControllers();
        loadingMoreRef.current = false;
        setConfig(null);
        setConfigStatus('idle');
        setConfigErrorKind(null);
        setQuery(trimmed);
        setActiveQuery(trimmed);
        setOpen(true);
        setSessionId((value) => value + 1);
        setStatus('idle');
        setItems([]);
        setNextOffset(0);
        setHasMore(false);
        setLoadingMore(false);
        setLoadMoreErrorKind(null);
    }, [abortAllControllers]);

    const closePanel = useCallback((restoreFocus = false) => {
        setOpen(false);
        setConfig(null);
        setItems([]);
        loadingMoreRef.current = false;
        abortAllControllers();
        if (restoreFocus) {
            buttonRef.current?.focus();
        }
    }, [abortAllControllers]);

    const retryConfig = useCallback(() => {
        setSessionId((value) => value + 1);
    }, []);

    const retryGifs = useCallback(() => {
        setRetryNonce((value) => value + 1);
    }, []);

    useEffect(() => {
        mountedRef.current = true;
        const registration = registerGifPickerOpenListener(openWithQuery, {
            channel_id: draft?.channel_id,
            root_id: draft?.root_id,
        });
        listenerIdRef.current = registration.id;

        const textbox = findComposerTextbox(buttonRef.current);
        const handleTextboxFocus = () => {
            if (listenerIdRef.current !== null) {
                setActiveGifPickerListener(listenerIdRef.current);
            }
        };
        textbox?.addEventListener('focus', handleTextboxFocus);
        if (textbox === document.activeElement || buttonRef.current === document.activeElement) {
            handleTextboxFocus();
        }

        return () => {
            mountedRef.current = false;
            listenerIdRef.current = null;
            textbox?.removeEventListener('focus', handleTextboxFocus);
            registration.unregister();
            abortAllControllers();
        };
    }, [abortAllControllers, openWithQuery, draft?.channel_id, draft?.root_id]);

    // A mounted editor may be reused when switching channels.
    useEffect(() => {
        closePanel();
    }, [closePanel, draft?.channel_id, draft?.root_id]);

    useEffect(() => {
        if (!open) {
            return undefined;
        }
        const controller = new AbortController();
        controllersRef.current.add(controller);
        setConfigStatus('loading');
        setConfigErrorKind(null);
        fetchPickerConfig(controller.signal).then((nextConfig) => {
            if (!controller.signal.aborted) {
                setConfig(nextConfig);
                setConfigStatus('ready');
            }
        }).catch((error) => {
            if (!controller.signal.aborted) {
                if (error instanceof GifRequestError && error.kind === 'not_configured') {
                    setConfigErrorKind(error.provider === 'klipy' ? 'klipy_missing' : 'not_configured');
                } else {
                    setConfigErrorKind('error');
                }
                setConfigStatus('error');
            }
        }).finally(() => controllersRef.current.delete(controller));

        return () => {
            controller.abort();
            controllersRef.current.delete(controller);
        };
    }, [open, sessionId]);

    useEffect(() => {
        if (!open || activeQuery === query.trim()) {
            return undefined;
        }
        const trimmed = query.trim();
        if (trimmed === '') {
            setActiveQuery('');
            return undefined;
        }
        const timer = window.setTimeout(() => {
            setActiveQuery(trimmed);
        }, SEARCH_DEBOUNCE_MS);
        return () => {
            window.clearTimeout(timer);
        };
    }, [open, query, activeQuery]);

    useEffect(() => {
        if (!open || configStatus !== 'ready' || !config) {
            return undefined;
        }

        abortAllControllers();
        const generation = generationRef.current;
        loadingMoreRef.current = false;

        const controller = new AbortController();
        controllersRef.current.add(controller);
        setStatus('loading');
        setItems([]);
        setNextOffset(0);
        setHasMore(false);
        setLoadingMore(false);
        setLoadMoreErrorKind(null);

        fetchGifs({
            config,
            query: activeQuery,
            offset: 0,
            limit: PAGE_LIMIT,
            signal: controller.signal,
        }).then((page) => {
            controllersRef.current.delete(controller);
            if (!mountedRef.current || generation !== generationRef.current) {
                return;
            }
            setItems(page.items);
            setNextOffset(page.nextOffset);
            setHasMore(page.hasMore);
            setStatus('success');
        }).catch((error) => {
            controllersRef.current.delete(controller);
            if (!mountedRef.current || generation !== generationRef.current || isAbortError(error)) {
                return;
            }
            const nextStatus: GifStatus = error instanceof GifRequestError && error.kind === 'rate_limited' ? 'rate_limited' : 'error';
            setStatus(nextStatus);
        });

        return () => {
            controller.abort();
            controllersRef.current.delete(controller);
        };
    }, [open, configStatus, config, activeQuery, sessionId, retryNonce, abortAllControllers]);

    const loadMore = useCallback(async () => {
        if (!open || configStatus !== 'ready' || !config || status !== 'success' || loadingMore || loadingMoreRef.current || !hasMore) {
            return;
        }

        const offset = nextOffset;
        const generation = generationRef.current;
        const controller = new AbortController();
        controllersRef.current.add(controller);
        loadingMoreRef.current = true;
        setLoadingMore(true);
        setLoadMoreErrorKind(null);

        try {
            const page = await fetchGifs({
                config,
                query: activeQuery,
                offset,
                limit: PAGE_LIMIT,
                signal: controller.signal,
            });
            controllersRef.current.delete(controller);
            if (!mountedRef.current || generation !== generationRef.current) {
                return;
            }
            setItems((previous) => {
                if (config.provider === 'klipy') {
                    return [...previous, ...page.items];
                }
                const seen = new Set(previous.map((item) => item.id || item.postUrl));
                const additions = page.items.filter((item) => {
                    const key = item.id || item.postUrl;
                    if (seen.has(key)) {
                        return false;
                    }
                    seen.add(key);
                    return true;
                });
                return [...previous, ...additions];
            });
            setNextOffset(page.nextOffset);
            setHasMore(page.hasMore);
        } catch (error) {
            controllersRef.current.delete(controller);
            if (!mountedRef.current || generation !== generationRef.current || isAbortError(error)) {
                return;
            }
            if (error instanceof GifRequestError && error.kind === 'rate_limited') {
                setLoadMoreErrorKind('rate_limited');
            } else if (error instanceof GifRequestError && error.kind === 'not_configured') {
                setLoadMoreErrorKind('not_configured');
            } else {
                setLoadMoreErrorKind('error');
            }
        } finally {
            if (generation === generationRef.current) {
                loadingMoreRef.current = false;
                if (mountedRef.current) {
                    setLoadingMore(false);
                }
            }
        }
    }, [open, configStatus, config, status, loadingMore, hasMore, nextOffset, activeQuery]);

    const handleSelectGif = useCallback((item: GifItem) => {
        const message = typeof draft?.message === 'string' ? draft.message : '';
        let selection: TextSelection | null | undefined;
        try {
            selection = getSelectedText ? getSelectedText() : undefined;
        } catch {
            selection = undefined;
        }
        const nextMessage = buildGifInsertion(message, selection, item);
        if (typeof updateText === 'function') {
            updateText(nextMessage);
        }
        closePanel();
        focusComposerTextbox(buttonRef.current);
    }, [draft, getSelectedText, updateText, closePanel]);

    const handleButtonClick = () => {
        if (listenerIdRef.current !== null) {
            setActiveGifPickerListener(listenerIdRef.current);
        }
        if (open) {
            closePanel(false);
        } else {
            openWithQuery('');
        }
    };

    const handleButtonFocus = useCallback(() => {
        if (listenerIdRef.current !== null) {
            setActiveGifPickerListener(listenerIdRef.current);
        }
    }, []);

    const provider = config?.provider === 'klipy' || configErrorKind === 'klipy_missing' ? 'KLIPY' : 'GIPHY';
    let configErrorMessage: string | null = null;
    if (configErrorKind === 'not_configured' || configErrorKind === 'klipy_missing') {
        configErrorMessage = intl.formatMessage({
            id: 'gifPicker.notConfigured',
            defaultMessage: '{provider} is not configured. Ask a Mattermost administrator to add the API key.',
        }, {provider});
    } else if (configErrorKind === 'error') {
        configErrorMessage = intl.formatMessage({
            id: 'gifPicker.configError',
            defaultMessage: "Couldn't load GIF settings.",
        });
    }

    let loadMoreErrorMessage: string | null = null;
    if (loadMoreErrorKind === 'rate_limited') {
        loadMoreErrorMessage = intl.formatMessage({
            id: 'gifPicker.rateLimited',
            defaultMessage: '{provider} rate limit reached. Try again in a moment.',
        }, {provider});
    } else if (loadMoreErrorKind === 'not_configured') {
        loadMoreErrorMessage = intl.formatMessage({
            id: 'gifPicker.notConfigured',
            defaultMessage: '{provider} is not configured. Ask a Mattermost administrator to add the API key.',
        }, {provider});
    } else if (loadMoreErrorKind === 'error') {
        loadMoreErrorMessage = intl.formatMessage({
            id: 'gifPicker.loadMoreError',
            defaultMessage: "Couldn't load more GIFs.",
        });
    }

    const buttonLabel = intl.formatMessage({id: 'gifPicker.button.label', defaultMessage: 'Open GIF picker'});
    const buttonTitle = intl.formatMessage({id: 'gifPicker.button.title', defaultMessage: 'GIF picker'});

    return (
        <>
            <button
                ref={buttonRef}
                type='button'
                className={open ? 'gif-picker-button gif-picker-button--active' : 'gif-picker-button'}
                aria-label={buttonLabel}
                title={buttonTitle}
                aria-haspopup='dialog'
                aria-expanded={open}
                onClick={handleButtonClick}
                onFocus={handleButtonFocus}
            >
                <span
                    className='gif-picker-button__icon'
                    aria-hidden={true}
                >
                    {'GIF'}
                </span>
            </button>
            {open && (
                <GifPickerPanel
                    provider={provider}
                    anchorRef={buttonRef}
                    query={query}
                    activeQuery={activeQuery}
                    onQueryChange={setQuery}
                    onClose={closePanel}
                    onSelectGif={handleSelectGif}
                    onRetry={retryGifs}
                    onRetryConfig={retryConfig}
                    onLoadMore={loadMore}
                    configStatus={configStatus}
                    configError={configErrorMessage}
                    status={status}
                    errorMessage={null}
                    items={items}
                    hasMore={hasMore}
                    loadingMore={loadingMore}
                    loadMoreError={loadMoreErrorMessage}
                    sessionId={sessionId}
                />
            )}
        </>
    );
}
