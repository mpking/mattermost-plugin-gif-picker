import manifest from 'manifest';
import type {ComponentType} from 'react';

import {openGifPicker} from './events';
import GifPickerButton from './gif_picker_button';
import type {PostEditorActionProps} from './gif_picker_button';

import en from '../i18n/en.json';

export type SlashCommandArgs = Record<string, unknown>;
export type SlashCommandHookResult = {message: string; args: SlashCommandArgs} | Record<string, never>;

export type PluginRegistry = {
    registerPostEditorActionComponent(component: ComponentType<PostEditorActionProps>): string;
    registerSlashCommandWillBePostedHook(
        hook: (message: string, args: SlashCommandArgs) => SlashCommandHookResult | Promise<SlashCommandHookResult>,
    ): string;
    registerTranslations?(getTranslationsForLocale: (locale: string) => {[key: string]: string}): void;
    unregisterComponent(componentId: string): void;
};

const GIF_COMMAND_PATTERN = /^\/gif(?:\s+([\s\S]*))?$/i;

export function parseGifCommand(message: string): {isGifCommand: boolean; query: string} {
    if (typeof message !== 'string') {
        return {isGifCommand: false, query: ''};
    }
    const match = GIF_COMMAND_PATTERN.exec(message.trim());
    if (!match) {
        return {isGifCommand: false, query: ''};
    }
    return {isGifCommand: true, query: (match[1] ?? '').trim()};
}

export function createSlashCommandWillBePostedHook(): (message: string, args: SlashCommandArgs) => SlashCommandHookResult {
    return (message, args) => {
        const parsed = parseGifCommand(message);
        if (!parsed.isGifCommand) {
            return {message, args};
        }
        if (!openGifPicker(parsed.query, args)) {
            return {message, args};
        }
        const suppressed: Record<string, never> = {};
        return suppressed;
    };
}

export default class Plugin {
    private registry?: PluginRegistry;
    private componentId?: string;
    private hookId?: string;
    private store?: unknown;

    public initialize(registry: PluginRegistry, store: unknown): void {
        this.registry = registry;
        this.store = store;
        this.componentId = registry.registerPostEditorActionComponent(GifPickerButton);
        this.hookId = registry.registerSlashCommandWillBePostedHook(createSlashCommandWillBePostedHook());
        if (typeof registry.registerTranslations === 'function') {
            registry.registerTranslations((locale) => (locale.toLowerCase().startsWith('en') ? en : {}));
        }
    }

    public uninitialize(): void {
        if (this.registry) {
            if (this.componentId) {
                this.registry.unregisterComponent(this.componentId);
            }
            if (this.hookId) {
                this.registry.unregisterComponent(this.hookId);
            }
        }
        this.registry = undefined;
        this.componentId = undefined;
        this.hookId = undefined;
    }
}

declare global {
    interface Window {
        registerPlugin(pluginId: string, plugin: Plugin): void;
    }
}

if (typeof window !== 'undefined' && typeof window.registerPlugin === 'function') {
    window.registerPlugin(manifest.id, new Plugin());
}
