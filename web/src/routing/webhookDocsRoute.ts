import { preloadableLazy } from './preloadableLazy';

export const webhookDocsRoute = {
  path: '/developers/webhooks',
  ...preloadableLazy(() =>
    import('../features/WebhookDocs/WebhookDocsPage').then((m) => ({ default: m.WebhookDocsPage })),
  ),
};
