export type ComposerContext = {
    channel_id?: string;
    root_id?: string;
};

type ListenerEntry = ComposerContext & {
    id: number;
    listener: (query: string) => void;
};

const listeners = new Map<number, ListenerEntry>();
let nextListenerId = 1;
let activeListenerId: number | null = null;

export function registerGifPickerOpenListener(listener: ListenerEntry['listener'], context: ComposerContext) {
    const id = nextListenerId++;
    listeners.set(id, {id, listener, ...context});

    return {
        id,
        unregister: () => {
            listeners.delete(id);
            if (activeListenerId === id) {
                activeListenerId = null;
            }
        },
    };
}

export function setActiveGifPickerListener(id: number): void {
    if (listeners.has(id)) {
        activeListenerId = id;
    }
}

export function openGifPicker(query: string, args: Record<string, unknown>): boolean {
    const channel = typeof args.channel_id === 'string' ? args.channel_id : undefined;
    const root = typeof args.root_id === 'string' ? args.root_id : '';
    const candidates = Array.from(listeners.values()).filter((entry) => {
        return (!channel || !entry.channel_id || entry.channel_id === channel) &&
            (entry.root_id === undefined || entry.root_id === root);
    });

    // Prefer the command's destination. Fall back to focus for older drafts
    // without IDs, or to the server if multiple composers are ambiguous.
    const exact = candidates.filter((entry) => entry.channel_id === channel && entry.root_id === root);
    const matches = exact.length ? exact : candidates;
    const entry = matches.length === 1 ? matches[0] : matches.find(({id}) => id === activeListenerId);
    if (!entry) {
        return false;
    }
    entry.listener(query);
    return true;
}
