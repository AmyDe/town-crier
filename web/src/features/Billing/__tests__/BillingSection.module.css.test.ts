import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, it, expect } from 'vitest';

const css = readFileSync(resolve(__dirname, '../BillingSection.module.css'), 'utf8');

describe('BillingSection.module.css', () => {
  it('draws no ring round the status text that takes focus from code', () => {
    expect(css).toMatch(/\.status:focus\s*\{[^}]*outline:\s*none/);
  });

  it('leaves the focus rings of buttons and links alone', () => {
    expect(css.match(/outline:\s*none/g)).toHaveLength(1);
  });
});
