import { createRoot } from 'react-dom/client';
import { flushSync } from 'react-dom';
import { MemoryRouter } from 'react-router';
import { describe, it, expect } from 'vitest';
import { AppRoutes } from '../../AppRoutes';
import { webhookDocsRoute } from '../webhookDocsRoute';

describe('webhook docs route', () => {
  it('shows the docs in the first render after the preload', async () => {
    await webhookDocsRoute.preload();
    const container = document.createElement('div');
    const root = createRoot(container);

    flushSync(() => {
      root.render(
        <MemoryRouter initialEntries={[webhookDocsRoute.path]}>
          <AppRoutes />
        </MemoryRouter>,
      );
    });

    expect(container.querySelector('h1')?.textContent).toBe('Webhooks');
    root.unmount();
  });
});
