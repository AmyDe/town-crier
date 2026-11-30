import { renderToString } from 'react-dom/server';
import { MemoryRouter } from 'react-router';
import {
  WEBHOOK_DOCS_TITLE,
  WebhookDocsPage,
} from '../features/WebhookDocs/WebhookDocsPage';
import type { PageMetadata } from './pageMetadata';

export { applyPageMetadata } from './pageMetadata';

const DESCRIPTION =
  'How Town Crier webhooks send your planning alerts as signed JSON, Slack or Discord messages, with payload, header and signature details.';
const PAGE_URL = 'https://towncrierapp.uk/developers/webhooks';

/** The webhook docs markup and page metadata, as a signed-out visitor sees it. */
export function renderWebhookDocs(): PageMetadata & { html: string } {
  const html = renderToString(
    <MemoryRouter initialEntries={['/developers/webhooks']}>
      <WebhookDocsPage />
    </MemoryRouter>,
  );

  return { html, title: WEBHOOK_DOCS_TITLE, description: DESCRIPTION, url: PAGE_URL };
}
