// @vitest-environment node
import { describe, it, expect } from 'vitest';
import shell from '../../../index.html?raw';
import { applyPageMetadata } from '../pageMetadata';

const metadata = {
  title: 'Docs | Town Crier',
  description: 'Signed "JSON" & $& messages.',
  url: 'https://towncrierapp.uk/developers/webhooks',
};
const escaped = 'Signed &quot;JSON&quot; &amp; $&amp; messages.';

describe('applyPageMetadata', () => {
  it('replaces every homepage title, description and og value', () => {
    const page = applyPageMetadata(shell, metadata);

    expect(page).toContain('<title>Docs | Town Crier</title>');
    expect(page).toContain(`<meta name="description" content="${escaped}" />`);
    expect(page).toContain('<meta property="og:title" content="Docs | Town Crier" />');
    expect(page).toContain(`<meta property="og:description" content="${escaped}" />`);
    expect(page).toContain(`<meta property="og:url" content="${metadata.url}" />`);
    expect(page).toContain(`<link rel="canonical" href="${metadata.url}">`);
    expect(page).not.toContain('Planning Application Alerts for Your Area');
    expect(page).not.toContain('Monitor UK local authority');
    expect(page).not.toContain('content="https://towncrierapp.uk"');
  });

  it.each([
    '<title>',
    'name="description"',
    'property="og:title"',
    'property="og:description"',
    'property="og:url"',
    '</head>',
  ])('throws when the shell has no %s', (tag) => {
    const brokenShell = shell.replace(tag, 'removed');

    expect(() => applyPageMetadata(brokenShell, metadata)).toThrow(tag);
  });
});
