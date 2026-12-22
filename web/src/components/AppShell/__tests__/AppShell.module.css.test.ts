import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

const cssPath = resolve(__dirname, '../AppShell.module.css');

describe('AppShell.module.css (mobile overflow regression, tc-q2h0s)', () => {
  const css = readFileSync(cssPath, 'utf-8');

  it('sets min-width: 0 on .main so it can shrink below its flex-item content width', () => {
    const block = css.match(/\.main\s*\{[^}]*\}/s)?.[0] ?? '';

    // Without min-width: 0 the flex item cannot shrink below min-content and narrow viewports overflow.
    expect(block).toMatch(/\bmin-width\s*:\s*0\s*;/);
  });
});
