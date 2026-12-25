import { matchPath } from 'react-router';
import { accountDeletionRoute } from './accountDeletionRoute';
import { webhookDocsRoute } from './webhookDocsRoute';

const PRERENDERED_ROUTES = [webhookDocsRoute, accountDeletionRoute];

/**
 * Calls `render` once. At a prerendered lazy route it first waits for the page chunk, because the
 * first client render replaces the prerendered markup. A failed preload does not block the render.
 */
export async function renderWhenReady(
  pathname: string,
  render: () => void,
  preload?: () => Promise<void>,
): Promise<void> {
  const route = PRERENDERED_ROUTES.find((r) => matchPath(r.path, pathname));
  if (route) {
    // The lazy route loads the chunk again and handles a repeated failure.
    await (preload ?? route.preload)().catch(() => undefined);
  }
  render();
}
