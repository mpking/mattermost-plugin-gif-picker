import {render} from '@testing-library/react';
import type {RenderResult} from '@testing-library/react';
import type {ReactElement, ReactNode} from 'react';
import {IntlProvider} from 'react-intl';

type IntlWrapperProps = {
    children: ReactNode;
};

function IntlWrapper({children}: IntlWrapperProps) {
    return (
        <IntlProvider
            locale='en'
            defaultLocale='en'
            messages={{}}
            onError={() => undefined}
        >
            {children}
        </IntlProvider>
    );
}

export function renderWithIntl(ui: ReactElement): RenderResult {
    return render(ui, {wrapper: IntlWrapper});
}

export function jsonResponse(body: unknown, status = 200): Response {
    return {
        ok: status >= 200 && status < 300,
        status,
        json: async () => body,
    } as unknown as Response;
}

export async function flushMicrotasks(): Promise<void> {
    await Promise.resolve();
    await Promise.resolve();
    await Promise.resolve();
    await Promise.resolve();
    await Promise.resolve();
    await Promise.resolve();
    await Promise.resolve();
    await Promise.resolve();
    await Promise.resolve();
    await Promise.resolve();
}
