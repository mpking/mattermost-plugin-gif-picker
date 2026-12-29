import type {GifItem} from './provider';
import {sanitizeTitle} from './provider';

export type TextSelection = {
    start?: number;
    end?: number;
};

function hasValidSelection(message: string, selection: TextSelection | null | undefined): selection is {start: number; end: number} {
    if (!selection) {
        return false;
    }
    const {start, end} = selection;
    if (typeof start !== 'number' || typeof end !== 'number') {
        return false;
    }
    if (!Number.isInteger(start) || !Number.isInteger(end)) {
        return false;
    }
    return start >= 0 && end >= start && end <= message.length;
}

export function formatGifMarkdown(item: Pick<GifItem, 'title' | 'postUrl'>): string {
    return `![${sanitizeTitle(item.title)}](${item.postUrl})`;
}

export function buildGifInsertion(
    message: string,
    selection: TextSelection | null | undefined,
    item: Pick<GifItem, 'title' | 'postUrl'>,
): string {
    const markdown = formatGifMarkdown(item);

    if (hasValidSelection(message, selection)) {
        const before = message.slice(0, selection.start);
        const after = message.slice(selection.end);
        const needsLeadingSpace = before.length > 0 && !(/\s$/).test(before);
        const needsTrailingSpace = after.length > 0 && !(/^\s/).test(after);
        const leading = needsLeadingSpace ? ' ' : '';
        const trailing = needsTrailingSpace ? ' ' : '';
        return `${before}${leading}${markdown}${trailing}${after}`;
    }

    if (message === '') {
        return markdown;
    }
    if ((/\s$/).test(message)) {
        return `${message}${markdown}`;
    }
    return `${message} ${markdown}`;
}
