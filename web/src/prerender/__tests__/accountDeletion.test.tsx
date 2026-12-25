// @vitest-environment node
import { describe, it, expect } from 'vitest';
import { renderAccountDeletion } from '../accountDeletion';

describe('renderAccountDeletion', () => {
  it('renders the page without a DOM', () => {
    expect(typeof window).toBe('undefined');

    const { html, title, description, url } = renderAccountDeletion();

    expect(html).toMatch(/<h1[^>]*>Delete your Town Crier account<\/h1>/);
    expect(title).toBe('Delete your account | Town Crier');
    expect(description).toBe(
      'How to delete your Town Crier account in the app or on the web, what we delete and what we keep.',
    );
    expect(url).toBe('https://towncrierapp.uk/account-deletion');
  });
});
