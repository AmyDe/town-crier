import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { describe, it, expect } from 'vitest';
import { AccountDeletionPage } from '../AccountDeletionPage';

function renderPage() {
  return render(
    <MemoryRouter>
      <AccountDeletionPage />
    </MemoryRouter>,
  );
}

describe('AccountDeletionPage', () => {
  it('features account deletion and names the app and the developer', () => {
    renderPage();

    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Delete your Town Crier account');
    expect(screen.getByRole('main')).toHaveTextContent('Ivo and the Bea Ltd');
  });

  it('gives the steps for the app and the web', () => {
    renderPage();

    const main = screen.getByRole('main');
    expect(main).toHaveTextContent('open Settings, tap Delete Account, then tap Delete');
    expect(main).toHaveTextContent('open Settings, choose Delete Account, then Delete');
    expect(screen.getByRole('link', { name: 'Go to Settings' })).toHaveAttribute('href', '/settings');
  });

  it('gives the privacy email address for people who cannot sign in', () => {
    renderPage();

    expect(screen.getByRole('link', { name: 'privacy@towncrierapp.uk' })).toHaveAttribute(
      'href',
      'mailto:privacy@towncrierapp.uk',
    );
  });

  it('says that deletion does not cancel an App Store subscription', () => {
    renderPage();

    expect(screen.getByRole('main')).toHaveTextContent("doesn't cancel an App Store subscription");
    expect(screen.getByRole('link', { name: 'Manage your App Store subscriptions' })).toHaveAttribute(
      'href',
      'https://apps.apple.com/account/subscriptions',
    );
  });

  it('says that deletion ends a website subscription without a refund', () => {
    renderPage();

    const main = screen.getByRole('main');
    expect(main).toHaveTextContent('ends your subscription straight away, without a refund');
    expect(main).toHaveTextContent('If you bought Pro for life on this website, you lose it');
    expect(main).toHaveTextContent('Stripe keeps the records of your payments');
    expect(screen.getByRole('link', { name: 'Terms' })).toHaveAttribute('href', '/legal/terms');
    expect(screen.getByRole('link', { name: 'support@towncrierapp.uk' })).toHaveAttribute(
      'href',
      'mailto:support@towncrierapp.uk',
    );
  });

  it('states how long the things we keep are kept', () => {
    renderPage();

    const main = screen.getByRole('main');
    expect(main).toHaveTextContent('deleted after 30 days');
    expect(main).toHaveTextContent('up to 35 days');
  });

  it('does not offer Android or Google Play', () => {
    renderPage();

    expect(screen.getByRole('main').textContent).not.toMatch(/android|google play|play store/i);
  });

  it('sets the document title', () => {
    renderPage();

    expect(document.title).toBe('Delete your account | Town Crier');
  });
});
