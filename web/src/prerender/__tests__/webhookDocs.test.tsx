// @vitest-environment node
import { describe, it, expect } from 'vitest';
import { renderWebhookDocs } from '../webhookDocs';

function asText(html: string): string {
  return html
    .replaceAll('&#x27;', "'")
    .replaceAll('&quot;', '"')
    .replaceAll('&amp;', '&');
}

describe('renderWebhookDocs', () => {
  it('renders the docs page without a DOM', () => {
    expect(typeof window).toBe('undefined');

    const { html, title, description, url } = renderWebhookDocs();
    const text = asText(html);

    expect(text).toMatch(/<h1[^>]*>Webhooks<\/h1>/);
    expect(text).toContain('Set up a webhook');
    expect(text).toContain('Check the signature');
    expect(title).toBe('Webhooks | Town Crier');
    expect(description).toBe(
      'How Town Crier webhooks send your planning alerts as signed JSON, Slack or Discord messages, with payload, header and signature details.',
    );
    expect(url).toBe('https://towncrierapp.uk/developers/webhooks');
  });
});
