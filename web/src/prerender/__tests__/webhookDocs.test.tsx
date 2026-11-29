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

    const { html, title } = renderWebhookDocs();
    const text = asText(html);

    expect(text).toMatch(/<h1[^>]*>Webhooks<\/h1>/);
    expect(text).toContain('Set up a webhook');
    expect(text).toContain('Check the signature');
    expect(title).toBe('Webhooks | Town Crier');
  });
});
