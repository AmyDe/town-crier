import { matchPath } from 'react-router';
import { webhookDocsRoute } from './webhookDocsRoute';

/**
 * Calls `render` once. At the webhook docs route it first waits for the page chunk, because the
 * first client render replaces the prerendered markup. A failed preload does not block the render.
 */
export async function renderWhenReady(
  pathname: string,
  render: () => void,
  preload: () => Promise<void> = webhookDocsRoute.preload,
): Promise<void> {
  if (matchPath(webhookDocsRoute.path, pathname)) {
    // The lazy route loads the chunk again and handles a repeated failure.
    await preload().catch(() => undefined);
  }
  render();
}
