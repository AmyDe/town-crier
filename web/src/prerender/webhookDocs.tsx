import { renderToString } from 'react-dom/server';
import { MemoryRouter } from 'react-router';
import {
  WEBHOOK_DOCS_TITLE,
  WebhookDocsPage,
} from '../features/WebhookDocs/WebhookDocsPage';

/** The webhook docs markup and document title, as a signed-out visitor sees it. */
export function renderWebhookDocs(): { html: string; title: string } {
  const html = renderToString(
    <MemoryRouter initialEntries={['/developers/webhooks']}>
      <WebhookDocsPage />
    </MemoryRouter>,
  );

  return { html, title: WEBHOOK_DOCS_TITLE };
}
