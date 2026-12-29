import type {CSSProperties, KeyboardEvent as ReactKeyboardEvent, RefObject, UIEvent as ReactUIEvent} from 'react';
import {useCallback, useEffect, useRef, useState} from 'react';
import {createPortal} from 'react-dom';
import {useIntl} from 'react-intl';

import {
    GIPHY_ATTRIBUTION_URL,
    PANEL_GAP_PX,
    PANEL_MAX_HEIGHT_PX,
    PANEL_WIDTH_PX,
    SCROLL_LOAD_THRESHOLD_PX,
} from './constants';
import type {GifItem} from './provider';
import './gif_picker.css';

export type ConfigStatus = 'idle' | 'loading' | 'ready' | 'error';
export type GifStatus = 'idle' | 'loading' | 'success' | 'error' | 'rate_limited';

export type GifPickerPanelProps = {
    provider: 'GIPHY' | 'KLIPY';
    anchorRef: RefObject<HTMLElement>;
    query: string;
    activeQuery: string;
    onQueryChange: (query: string) => void;
    onClose: (restoreFocus?: boolean) => void;
    onSelectGif: (item: GifItem) => void;
    onRetry: () => void;
    onRetryConfig: () => void;
    onLoadMore: () => void;
    configStatus: ConfigStatus;
    configError: string | null;
    status: GifStatus;
    errorMessage: string | null;
    items: GifItem[];
    hasMore: boolean;
    loadingMore: boolean;
    loadMoreError: string | null;
    sessionId: number;
};

const SKELETON_KEYS = ['s1', 's2', 's3', 's4', 's5', 's6', 's7', 's8', 's9'];
const DEFAULT_COLUMNS = 3;
const PANEL_VERTICAL_MARGIN_PX = 8;
const PANEL_MIN_HEIGHT_PX = 200;
const PANEL_ABOVE_PREFERRED_SPACE_PX = 320;
const DEFAULT_VIEWPORT_WIDTH_PX = 1024;
const DEFAULT_VIEWPORT_HEIGHT_PX = 768;

function computePanelStyle(anchor: HTMLElement): CSSProperties {
    const rect = anchor.getBoundingClientRect();
    const viewportWidth = window.innerWidth || DEFAULT_VIEWPORT_WIDTH_PX;
    const viewportHeight = window.innerHeight || DEFAULT_VIEWPORT_HEIGHT_PX;
    const width = Math.min(PANEL_WIDTH_PX, Math.max(0, viewportWidth - (PANEL_GAP_PX * 2)));
    const centeredLeft = rect.left + ((rect.width - width) / 2);
    const maxLeft = Math.max(PANEL_GAP_PX, viewportWidth - width - PANEL_GAP_PX);
    const left = Math.min(Math.max(PANEL_GAP_PX, centeredLeft), maxLeft);
    const maxHeight = Math.min(PANEL_MAX_HEIGHT_PX, Math.max(PANEL_MIN_HEIGHT_PX, viewportHeight - (PANEL_VERTICAL_MARGIN_PX * 2)));
    const spaceAbove = rect.top - PANEL_GAP_PX - PANEL_VERTICAL_MARGIN_PX;
    const spaceBelow = viewportHeight - rect.bottom - PANEL_GAP_PX - PANEL_VERTICAL_MARGIN_PX;
    const openAbove = spaceAbove >= Math.min(maxHeight, PANEL_ABOVE_PREFERRED_SPACE_PX) || spaceAbove >= spaceBelow;

    if (openAbove) {
        const height = Math.max(PANEL_MIN_HEIGHT_PX, Math.min(maxHeight, spaceAbove));
        const top = Math.max(PANEL_VERTICAL_MARGIN_PX, rect.top - PANEL_GAP_PX - height);
        return {position: 'fixed', left, top, width, maxHeight: height};
    }

    const height = Math.max(PANEL_MIN_HEIGHT_PX, Math.min(maxHeight, spaceBelow));
    const rawTop = Math.min(viewportHeight - PANEL_VERTICAL_MARGIN_PX - height, rect.bottom + PANEL_GAP_PX);
    const top = Math.max(PANEL_VERTICAL_MARGIN_PX, rawTop);
    return {position: 'fixed', left, top, width, maxHeight: height};
}

export default function GifPickerPanel({
    provider,
    anchorRef,
    query,
    activeQuery,
    onQueryChange,
    onClose,
    onSelectGif,
    onRetry,
    onRetryConfig,
    onLoadMore,
    configStatus,
    configError,
    status,
    errorMessage,
    items,
    hasMore,
    loadingMore,
    loadMoreError,
    sessionId,
}: GifPickerPanelProps) {
    const intl = useIntl();
    const panelRef = useRef<HTMLDivElement>(null);
    const bodyRef = useRef<HTMLDivElement>(null);
    const searchInputRef = useRef<HTMLInputElement>(null);
    const gridRef = useRef<HTMLDivElement>(null);
    const itemRefs = useRef<Array<HTMLButtonElement | null>>([]);
    const [activeIndex, setActiveIndex] = useState(-1);
    const [panelStyle, setPanelStyle] = useState<CSSProperties>({});

    const updatePosition = useCallback(() => {
        const anchor = anchorRef.current;
        if (anchor) {
            const next = computePanelStyle(anchor);
            setPanelStyle((current) => (
                current.left === next.left && current.top === next.top &&
                current.width === next.width && current.maxHeight === next.maxHeight ? current : next
            ));
        }
    }, [anchorRef]);

    useEffect(() => {
        updatePosition();
        let frame: number | undefined;
        const schedulePosition = (event: Event) => {
            if (frame !== undefined || (event.target instanceof Node && panelRef.current?.contains(event.target))) {
                return;
            }
            frame = window.requestAnimationFrame(() => {
                frame = undefined;
                updatePosition();
            });
        };
        window.addEventListener('resize', schedulePosition);
        window.addEventListener('scroll', schedulePosition, true);
        return () => {
            if (frame !== undefined) {
                window.cancelAnimationFrame(frame);
            }
            window.removeEventListener('resize', schedulePosition);
            window.removeEventListener('scroll', schedulePosition, true);
        };
    }, [updatePosition]);

    useEffect(() => {
        setActiveIndex(-1);
        searchInputRef.current?.focus();
    }, [sessionId]);

    useEffect(() => {
        setActiveIndex(-1);
        if (bodyRef.current) {
            bodyRef.current.scrollTop = 0;
        }
    }, [activeQuery, sessionId]);

    useEffect(() => {
        const handleOutsideMouseDown = (event: MouseEvent | TouchEvent) => {
            const target = event.target;
            if (!(target instanceof Node)) {
                return;
            }
            if (panelRef.current?.contains(target) || anchorRef.current?.contains(target)) {
                return;
            }
            onClose(false);
        };

        document.addEventListener('mousedown', handleOutsideMouseDown);
        document.addEventListener('touchstart', handleOutsideMouseDown);
        return () => {
            document.removeEventListener('mousedown', handleOutsideMouseDown);
            document.removeEventListener('touchstart', handleOutsideMouseDown);
        };
    }, [anchorRef, onClose]);

    useEffect(() => {
        const handleKeyDown = (event: KeyboardEvent) => {
            if (event.key === 'Escape') {
                event.preventDefault();
                event.stopPropagation();
                onClose(true);
            }
        };

        document.addEventListener('keydown', handleKeyDown);
        return () => {
            document.removeEventListener('keydown', handleKeyDown);
        };
    }, [onClose]);

    const getColumnCount = () => {
        const grid = gridRef.current;
        if (!grid) {
            return DEFAULT_COLUMNS;
        }
        const template = window.getComputedStyle(grid).gridTemplateColumns;
        if (!template || template === 'none') {
            return DEFAULT_COLUMNS;
        }
        const columns = template.trim().split(/\s+/).filter(Boolean).length;
        return columns > 0 ? columns : DEFAULT_COLUMNS;
    };

    const focusSearchInput = () => {
        searchInputRef.current?.focus();
        setActiveIndex(-1);
    };

    const focusItem = (index: number) => {
        const target = itemRefs.current[index];
        if (!target) {
            return;
        }
        target.focus();
        setActiveIndex(index);
    };

    const handleInputKeyDown = (event: ReactKeyboardEvent<HTMLInputElement>) => {
        if (event.key === 'ArrowDown' && items.length > 0) {
            event.preventDefault();
            focusItem(0);
        }
    };

    const handleItemKeyDown = (event: ReactKeyboardEvent<HTMLButtonElement>, index: number) => {
        const lastIndex = items.length - 1;
        if (event.key === 'ArrowRight') {
            event.preventDefault();
            focusItem(Math.min(lastIndex, index + 1));
            return;
        }
        if (event.key === 'ArrowLeft') {
            event.preventDefault();
            focusItem(Math.max(0, index - 1));
            return;
        }
        if (event.key === 'ArrowDown') {
            event.preventDefault();
            const nextIndex = index + getColumnCount();
            if (nextIndex <= lastIndex) {
                focusItem(nextIndex);
            }
            return;
        }
        if (event.key === 'ArrowUp') {
            event.preventDefault();
            const nextIndex = index - getColumnCount();
            if (nextIndex >= 0) {
                focusItem(nextIndex);
            } else {
                focusSearchInput();
            }
            return;
        }
        if (event.key === 'Home') {
            event.preventDefault();
            focusItem(0);
            return;
        }
        if (event.key === 'End') {
            event.preventDefault();
            focusItem(lastIndex);
            return;
        }
        if (event.key === 'Enter' || event.key === ' ') {
            event.preventDefault();
            onSelectGif(items[index]);
        }
    };

    const handleBodyScroll = (event: ReactUIEvent<HTMLDivElement>) => {
        const target = event.currentTarget;
        const distanceFromBottom = target.scrollHeight - target.scrollTop - target.clientHeight;
        if (hasMore && !loadingMore && loadMoreError === null && distanceFromBottom <= SCROLL_LOAD_THRESHOLD_PX) {
            onLoadMore();
        }
    };

    const configLoading = configStatus === 'idle' || configStatus === 'loading';
    const gifLoading = configStatus === 'ready' && (status === 'idle' || status === 'loading');
    const isLoading = configLoading || gifLoading;
    const showConfigError = configStatus === 'error';
    const showRateLimited = configStatus === 'ready' && status === 'rate_limited';
    const showGifError = configStatus === 'ready' && status === 'error';
    const showEmpty = configStatus === 'ready' && status === 'success' && items.length === 0 && !hasMore;
    const showGrid = configStatus === 'ready' && (items.length > 0 || hasMore) && !gifLoading;

    let errorText: string | null = null;
    let retryAction: (() => void) | null = null;
    if (showConfigError) {
        errorText = configError ?? intl.formatMessage({id: 'gifPicker.configError', defaultMessage: 'Couldn\'t load GIF settings.'});
        retryAction = onRetryConfig;
    } else if (showRateLimited) {
        errorText = intl.formatMessage({
            id: 'gifPicker.rateLimited',
            defaultMessage: '{provider} rate limit reached. Try again in a moment.',
        }, {provider});
        retryAction = onRetry;
    } else if (showGifError) {
        errorText = errorMessage ?? intl.formatMessage({id: 'gifPicker.error', defaultMessage: 'Couldn\'t load GIFs.'});
        retryAction = onRetry;
    }

    const retryLabel = intl.formatMessage({id: 'gifPicker.retry', defaultMessage: 'Try again'});
    const dialog = (
        <div
            ref={panelRef}
            className='gif-picker-panel'
            style={panelStyle}
            role='dialog'
            aria-label={intl.formatMessage({id: 'gifPicker.dialog.label', defaultMessage: 'GIF picker'})}
        >
            <div className='gif-picker-panel__header'>
                <div className='gif-picker-panel__search'>
                    <input
                        ref={searchInputRef}
                        className='gif-picker-panel__input'
                        type='search'
                        value={query}
                        placeholder={intl.formatMessage({id: 'gifPicker.search.placeholder', defaultMessage: 'Search {provider}'}, {provider})}
                        aria-label={intl.formatMessage({id: 'gifPicker.search.label', defaultMessage: 'Search {provider}'}, {provider})}
                        onChange={(event) => onQueryChange(event.target.value)}
                        onKeyDown={handleInputKeyDown}
                        autoComplete='off'
                        spellCheck={false}
                    />
                </div>
            </div>
            <div
                ref={bodyRef}
                className='gif-picker-panel__body'
                onScroll={handleBodyScroll}
            >
                {isLoading && (
                    <div
                        className='gif-picker-panel__state'
                        role='status'
                    >
                        <span className='gif-picker-visually-hidden'>
                            {intl.formatMessage({id: 'gifPicker.loading', defaultMessage: 'Loading GIFs'})}
                        </span>
                        <div
                            className='gif-picker-panel__skeleton-grid'
                            aria-hidden={true}
                        >
                            {SKELETON_KEYS.map((key) => (
                                <div
                                    key={key}
                                    className='gif-picker-panel__skeleton'
                                />
                            ))}
                        </div>
                    </div>
                )}
                {errorText !== null && retryAction !== null && (
                    <div
                        className='gif-picker-panel__state'
                        role='alert'
                    >
                        <p className='gif-picker-panel__state-message'>{errorText}</p>
                        <button
                            type='button'
                            className='gif-picker-panel__retry'
                            onClick={retryAction}
                        >
                            {retryLabel}
                        </button>
                    </div>
                )}
                {showEmpty && (
                    <div
                        className='gif-picker-panel__state'
                        role='status'
                    >
                        <p className='gif-picker-panel__state-message'>
                            {activeQuery === '' ?
                                intl.formatMessage({id: 'gifPicker.empty', defaultMessage: 'No GIFs found'}) :
                                intl.formatMessage(
                                    {id: 'gifPicker.emptyFor', defaultMessage: 'No GIFs found for "{query}"'},
                                    {query: activeQuery},
                                )}
                        </p>
                    </div>
                )}
                {showGrid && (
                    <>
                        <div
                            ref={gridRef}
                            className='gif-picker-panel__grid'
                        >
                            {items.map((item, index) => (
                                <button
                                    key={provider === 'KLIPY' ? `${item.id}-${index}` : item.id || item.postUrl}
                                    ref={(element) => {
                                        itemRefs.current[index] = element;
                                    }}
                                    type='button'
                                    className={
                                        index === activeIndex ?
                                            'gif-picker-panel__item gif-picker-panel__item--active' :
                                            'gif-picker-panel__item'
                                    }
                                    aria-label={intl.formatMessage(
                                        {id: 'gifPicker.item.label', defaultMessage: 'Select {title}'},
                                        {title: item.title},
                                    )}
                                    title={item.title}
                                    onClick={() => onSelectGif(item)}
                                    onFocus={() => setActiveIndex(index)}
                                    onKeyDown={(event) => handleItemKeyDown(event, index)}
                                >
                                    <img
                                        className='gif-picker-panel__item-image'
                                        src={item.previewUrl}
                                        alt={item.title}
                                        loading='lazy'
                                        draggable={false}
                                    />
                                </button>
                            ))}
                        </div>
                        {loadingMore && (
                            <div
                                className='gif-picker-panel__pagination'
                                role='status'
                            >
                                <p className='gif-picker-panel__pagination-message'>
                                    {intl.formatMessage({id: 'gifPicker.loadingMore', defaultMessage: 'Loading more GIFs…'})}
                                </p>
                            </div>
                        )}
                        {!loadingMore && loadMoreError !== null && (
                            <div
                                className='gif-picker-panel__pagination'
                                role='alert'
                            >
                                <p className='gif-picker-panel__pagination-message'>{loadMoreError}</p>
                                <button
                                    type='button'
                                    className='gif-picker-panel__retry'
                                    onClick={onLoadMore}
                                >
                                    {retryLabel}
                                </button>
                            </div>
                        )}
                        {hasMore && !loadingMore && loadMoreError === null && (
                            <div className='gif-picker-panel__pagination'>
                                <button
                                    type='button'
                                    className='gif-picker-panel__load-more'
                                    onClick={onLoadMore}
                                >
                                    {intl.formatMessage({id: 'gifPicker.loadMore', defaultMessage: 'Load more'})}
                                </button>
                            </div>
                        )}
                    </>
                )}
            </div>
            <footer className='gif-picker-panel__footer'>
                {provider === 'KLIPY' ? (
                    <span>{intl.formatMessage({id: 'gifPicker.klipyAttribution', defaultMessage: 'Powered by KLIPY'})}</span>
                ) : (
                    <img
                        className='gif-picker-attribution'
                        src={GIPHY_ATTRIBUTION_URL}
                        alt={intl.formatMessage({id: 'gifPicker.attribution', defaultMessage: 'Powered by GIPHY'})}
                        draggable={false}
                    />
                )}
            </footer>
        </div>
    );

    return createPortal(dialog, document.body);
}
