import { createRoot } from 'react-dom/client';
import { flushSync } from 'react-dom';
import { MemoryRouter } from 'react-router';
import { describe, it, expect } from 'vitest';
import { AppRoutes } from '../../AppRoutes';
import { accountDeletionRoute } from '../accountDeletionRoute';

describe('account deletion route', () => {
  it('shows the page without sign-in in the first render after the preload', async () => {
    expect(accountDeletionRoute.path).toBe('/account-deletion');
    await accountDeletionRoute.preload();
    const container = document.createElement('div');
    const root = createRoot(container);

    flushSync(() => {
      root.render(
        <MemoryRouter initialEntries={[accountDeletionRoute.path]}>
          <AppRoutes />
        </MemoryRouter>,
      );
    });

    expect(container.querySelector('h1')?.textContent).toBe('Delete your Town Crier account');
    root.unmount();
  });
});
