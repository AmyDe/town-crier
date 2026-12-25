import { mkdirSync, readdirSync, readFileSync, writeFileSync } from 'node:fs';

const MARKER = '<div id="root"></div>';

const dist = new URL('../dist/', import.meta.url);
const indexUrl = new URL('index.html', dist);

function fail(message) {
  console.error(`prerender-landing: ${message}`);
  process.exit(1);
}

const shell = readFileSync(indexUrl, 'utf-8');
writeFileSync(new URL('app.html', dist), shell);

if (!shell.includes(MARKER)) {
  fail(`dist/index.html does not contain ${MARKER}`);
}

const { renderLanding } = await import('../dist-ssr/landing.js');
const { html, jsonLd } = renderLanding();

if (!html) {
  fail('the landing render is empty');
}
if (!html.includes('Pricing')) {
  fail('the landing render does not contain "Pricing"');
}

const assets = new URL('assets/', dist);
const css = readdirSync(assets)
  .filter((file) => file.endsWith('.css'))
  .map((file) => readFileSync(new URL(file, assets), 'utf-8'))
  .join('\n');

const classNames = new Set(
  [...html.matchAll(/\sclass="([^"]*)"/g)]
    .flatMap((match) => match[1].split(/\s+/))
    .filter(Boolean),
);
if (classNames.size === 0) {
  fail('the landing render has no CSS classes');
}

const missing = [...classNames].filter((className) => {
  const escaped = className.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  return !new RegExp(`\\.${escaped}(?![\\w-])`).test(css);
});
if (missing.length > 0) {
  fail(`classes missing from dist/assets/*.css: ${missing.join(', ')}`);
}

const script = `<script type="application/ld+json">${jsonLd.replaceAll('<', '\\u003c')}</script>`;

// Function replacements stop "$" in the content from being read as a replacement pattern.
const page = shell
  .replace(MARKER, () => `<div id="root">${html}</div>`)
  .replace('</head>', () => `${script}</head>`);

writeFileSync(indexUrl, page);

async function writeLazyPage({ name, module, render, expected, file }) {
  const prerender = await import(`../dist-ssr/${module}.js`);
  const rendered = prerender[render]();
  if (!rendered.html.includes(expected)) {
    fail(`the ${name} render does not contain "${expected}"`);
  }

  const pageClasses = new Set(
    [...rendered.html.matchAll(/\sclass="([^"]*)"/g)]
      .flatMap((match) => match[1].split(/\s+/))
      .filter(Boolean),
  );
  const stylesheets = readdirSync(assets)
    .filter((asset) => asset.endsWith('.css'))
    .filter((asset) => {
      const sheet = readFileSync(new URL(asset, assets), 'utf-8');
      return [...pageClasses].some((className) => new RegExp(`\\.${className}(?![\\w-])`).test(sheet));
    })
    .filter((asset) => !shell.includes(`/assets/${asset}`));
  if (stylesheets.length === 0) {
    fail(`no stylesheet in dist/assets defines the ${name} classes`);
  }

  const links = stylesheets
    .map((asset) => `<link rel="stylesheet" crossorigin href="/assets/${asset}">`)
    .join('');

  const lazyPage = prerender
    .applyPageMetadata(shell, rendered)
    .replace(MARKER, () => `<div id="root">${rendered.html}</div>`)
    .replace('</head>', () => `${links}</head>`);

  const output = new URL(file, dist);
  mkdirSync(new URL('./', output), { recursive: true });
  writeFileSync(output, lazyPage);
}

// Each file is served through its rewrite in staticwebapp.config.json.
await writeLazyPage({
  name: 'webhook docs',
  module: 'webhookDocs',
  render: 'renderWebhookDocs',
  expected: 'Set up a webhook',
  file: 'developers/webhooks.html',
});
await writeLazyPage({
  name: 'account deletion',
  module: 'accountDeletion',
  render: 'renderAccountDeletion',
  expected: 'Delete your Town Crier account',
  file: 'account-deletion.html',
});
