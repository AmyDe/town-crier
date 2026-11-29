import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

const cssPath = resolve(__dirname, '../Pricing.module.css');

describe('Pricing.module.css (filed-notice tiers + rationed amber upsell)', () => {
  const css = readFileSync(cssPath, 'utf-8');

  it('gives every tier card a top rule (filed-notice pattern)', () => {
    const block = css.match(/\.card\s*\{[^}]*\}/s)?.[0] ?? '';
    expect(block).toContain('border-top: 2px solid var(--tc-text-primary)');
  });

  it('gives the recommended tier a 1.5px amber border, not a filled background', () => {
    const block = css.match(/\.recommended\s*\{[^}]*\}/s)?.[0] ?? '';
    expect(block).toContain('border: 1.5px solid var(--tc-amber)');
    expect(block).not.toContain('background: var(--tc-amber)');
  });

  it('sits the Recommended badge on the top border as an outline pill, not a filled one', () => {
    const block = css.match(/\.badge\s*\{[^}]*\}/s)?.[0] ?? '';
    expect(block).toContain('position: absolute');
    expect(block).toContain('text-transform: uppercase');
    expect(block).toMatch(/letter-spacing:\s*0\.\d+em/);
    expect(block).toContain('background: var(--tc-surface)');
    expect(block).toContain('border: 1.5px solid var(--tc-amber)');
  });

  it('shares row heights across cards with subgrid so dividers and feature rows line up', () => {
    const card = css.match(/\.card\s*\{[^}]*\}/s)?.[0] ?? '';
    const list = css.match(/\.featureList\s*\{[^}]*\}/s)?.[0] ?? '';
    expect(card).toContain('grid-template-rows: subgrid');
    expect(list).toContain('grid-template-rows: subgrid');
    expect(card).toContain('grid-row: span var(--card-rows)');
    expect(list).toContain('grid-row: span var(--feature-rows)');
  });

  it('is the only filled-amber container: the primary CTA button', () => {
    const primary = css.match(/\.ctaPrimary\s*\{[^}]*\}/s)?.[0] ?? '';
    const secondary = css.match(/\.ctaSecondary\s*\{[^}]*\}/s)?.[0] ?? '';
    expect(primary).toContain('background: var(--tc-amber)');
    expect(secondary).toContain('background: var(--tc-surface)');
    expect(secondary).toContain('border: 1px solid var(--tc-border)');
  });
});
