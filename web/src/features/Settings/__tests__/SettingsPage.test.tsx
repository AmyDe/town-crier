import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { MemoryRouter } from 'react-router';
import { SettingsPage } from '../SettingsPage';
import { SpySettingsRepository } from './spies/spy-settings-repository';
import { SpyWebhookRepository } from './spies/spy-webhook-repository';
import { freeUserProfile, proUserProfile } from './fixtures/user-profile.fixtures';
import { AuthProvider } from '../../../auth/auth-context';
import { SpyAuthPort } from '../../../auth/__tests__/spies/spy-auth-port';

vi.mock('../../../hooks/useTheme', () => ({
  useTheme: () => ({ theme: 'light' as const, toggleTheme: vi.fn() }),
}));

let spyAuth: SpyAuthPort;

function renderSettingsPage(repository: SpySettingsRepository) {
  spyAuth = new SpyAuthPort();
  return render(
    <MemoryRouter>
      <AuthProvider value={spyAuth}>
        <SettingsPage repository={repository} webhookRepository={new SpyWebhookRepository()} />
      </AuthProvider>
    </MemoryRouter>,
  );
}

describe('SettingsPage', () => {
  let spy: SpySettingsRepository;

  beforeEach(() => {
    spy = new SpySettingsRepository();
  });

  it('renders the page heading', async () => {
    renderSettingsPage(spy);

    expect(await screen.findByRole('heading', { name: /settings/i })).toBeInTheDocument();
  });

  it('renders profile info after loading', async () => {
    spy.fetchProfileResult = proUserProfile();

    renderSettingsPage(spy);

    expect(await screen.findByText('Pro')).toBeInTheDocument();
  });

  it('renders Free tier for free users', async () => {
    spy.fetchProfileResult = freeUserProfile();

    renderSettingsPage(spy);

    expect(await screen.findByText('Free')).toBeInTheDocument();
  });

  it('renders theme toggle', async () => {
    renderSettingsPage(spy);

    expect(await screen.findByLabelText(/switch to dark mode/i)).toBeInTheDocument();
  });

  it('renders export data button', async () => {
    renderSettingsPage(spy);

    expect(await screen.findByRole('button', { name: /export.*data/i })).toBeInTheDocument();
  });

  it('calls exportData when export button is clicked', async () => {
    const user = userEvent.setup();
    renderSettingsPage(spy);

    const button = await screen.findByRole('button', { name: /export.*data/i });
    await user.click(button);

    expect(spy.exportDataCalls).toBe(1);
  });

  it('renders delete account button', async () => {
    renderSettingsPage(spy);

    expect(await screen.findByRole('button', { name: /delete.*account/i })).toBeInTheDocument();
  });

  it('shows confirm dialog when delete account is clicked', async () => {
    const user = userEvent.setup();
    renderSettingsPage(spy);

    const deleteButton = await screen.findByRole('button', { name: /delete.*account/i });
    await user.click(deleteButton);

    expect(screen.getByRole('dialog')).toBeInTheDocument();
    expect(screen.getByText(/are you sure/i)).toBeInTheDocument();
  });

  it('warns a website subscriber in the dialog that deletion ends the plan without a refund', async () => {
    const user = userEvent.setup();
    spy.fetchProfileResult = proUserProfile({ subscriptionSource: 'stripe', subscriptionAutoRenew: true });
    renderSettingsPage(spy);

    await user.click(await screen.findByRole('button', { name: /delete.*account/i }));

    expect(screen.getByRole('dialog')).toHaveTextContent(
      'Your website subscription ends straight away, without a refund.',
    );
  });

  it('deletes account when confirm dialog is confirmed', async () => {
    const user = userEvent.setup();
    renderSettingsPage(spy);

    const deleteButton = await screen.findByRole('button', { name: /delete.*account/i });
    await user.click(deleteButton);

    const dialog = screen.getByRole('dialog');
    const confirmButton = within(dialog).getByRole('button', { name: /delete/i });
    await user.click(confirmButton);

    expect(spy.deleteAccountCalls).toBe(1);
    expect(spyAuth.logoutCalls).toBe(1);
  });

  it('renders attribution section', async () => {
    renderSettingsPage(spy);

    expect(await screen.findByText(/planit/i)).toBeInTheDocument();
    expect(screen.getByText(/open government licence/i)).toBeInTheDocument();
    expect(screen.getByText(/ordnance survey/i)).toBeInTheDocument();
    expect(screen.getByText(/openstreetmap/i)).toBeInTheDocument();
  });

  it('renders legal links', async () => {
    renderSettingsPage(spy);

    const privacyLink = await screen.findByRole('link', { name: /privacy/i });
    const termsLink = screen.getByRole('link', { name: /terms/i });

    expect(privacyLink).toHaveAttribute('href', '/legal/privacy');
    expect(termsLink).toHaveAttribute('href', '/legal/terms');
  });

  it('shows error message when profile load fails', async () => {
    spy.fetchProfileError = new Error('Network error');

    renderSettingsPage(spy);

    expect(await screen.findByText(/network error/i)).toBeInTheDocument();
  });

  it('shows loading state initially', () => {
    renderSettingsPage(spy);

    expect(screen.getByText(/loading/i)).toBeInTheDocument();
  });

  it('renders sign out button in Session section', async () => {
    renderSettingsPage(spy);

    expect(await screen.findByRole('button', { name: /sign out/i })).toBeInTheDocument();
  });

  it('calls logout when sign out button is clicked', async () => {
    const user = userEvent.setup();
    renderSettingsPage(spy);

    const button = await screen.findByRole('button', { name: /sign out/i });
    await user.click(button);

    expect(spyAuth.logoutCalls).toBe(1);
  });

  it('renders email digest toggle', async () => {
    spy.fetchProfileResult = freeUserProfile({ emailDigestEnabled: true });

    renderSettingsPage(spy);

    const toggle = await screen.findByRole('switch', { name: /email digest/i });
    expect(toggle).toHaveAttribute('aria-checked', 'true');
  });

  it('renders digest day picker when digest is enabled', async () => {
    spy.fetchProfileResult = freeUserProfile({ emailDigestEnabled: true, digestDay: 1 });

    renderSettingsPage(spy);

    const select = await screen.findByLabelText(/digest day/i);
    expect(select).toHaveValue('1');
  });

  it('hides digest day picker when digest is disabled', async () => {
    spy.fetchProfileResult = freeUserProfile({ emailDigestEnabled: false });

    renderSettingsPage(spy);

    await screen.findByRole('heading', { name: /notifications/i });
    expect(screen.queryByLabelText(/digest day/i)).not.toBeInTheDocument();
  });

  it('calls updateProfile when email digest is toggled off', async () => {
    const user = userEvent.setup();
    spy.fetchProfileResult = freeUserProfile({ emailDigestEnabled: true });

    renderSettingsPage(spy);

    const toggle = await screen.findByRole('switch', { name: /email digest/i });
    await user.click(toggle);

    expect(spy.updateProfileCalls).toBe(1);
    expect(spy.updateProfileLastRequest?.emailDigestEnabled).toBe(false);
  });

  it('calls updateProfile when digest day is changed', async () => {
    const user = userEvent.setup();
    spy.fetchProfileResult = freeUserProfile({ emailDigestEnabled: true, digestDay: 1 });

    renderSettingsPage(spy);

    const select = await screen.findByLabelText(/digest day/i);
    await user.selectOptions(select, '5');

    expect(spy.updateProfileCalls).toBe(1);
    expect(spy.updateProfileLastRequest?.digestDay).toBe(5);
  });

  it('renders saved-application decision push and email toggles reflecting current state', async () => {
    spy.fetchProfileResult = freeUserProfile({
      savedDecisionPush: true,
      savedDecisionEmail: false,
    });

    renderSettingsPage(spy);

    const pushToggle = await screen.findByRole('switch', {
      name: /saved applications.*push/i,
    });
    expect(pushToggle).toHaveAttribute('aria-checked', 'true');

    const emailToggle = screen.getByRole('switch', {
      name: /saved applications.*email/i,
    });
    expect(emailToggle).toHaveAttribute('aria-checked', 'false');
  });

  it('calls updateProfile when saved-application push toggle is clicked', async () => {
    const user = userEvent.setup();
    spy.fetchProfileResult = freeUserProfile({
      savedDecisionPush: true,
      savedDecisionEmail: true,
    });

    renderSettingsPage(spy);

    const pushToggle = await screen.findByRole('switch', {
      name: /saved applications.*push/i,
    });
    await user.click(pushToggle);

    expect(spy.updateProfileCalls).toBe(1);
    expect(spy.updateProfileLastRequest?.savedDecisionPush).toBe(false);
    expect(spy.updateProfileLastRequest?.savedDecisionEmail).toBe(true);
  });

  it('calls updateProfile when saved-application email toggle is clicked', async () => {
    const user = userEvent.setup();
    spy.fetchProfileResult = freeUserProfile({
      savedDecisionPush: true,
      savedDecisionEmail: true,
    });

    renderSettingsPage(spy);

    const emailToggle = await screen.findByRole('switch', {
      name: /saved applications.*email/i,
    });
    await user.click(emailToggle);

    expect(spy.updateProfileCalls).toBe(1);
    expect(spy.updateProfileLastRequest?.savedDecisionPush).toBe(true);
    expect(spy.updateProfileLastRequest?.savedDecisionEmail).toBe(false);
  });

  it('places the Webhooks section between Notifications and Appearance', async () => {
    renderSettingsPage(spy);
    await screen.findByRole('heading', { name: 'Webhooks' });

    const sections = screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent);
    const webhooks = sections.indexOf('Webhooks');

    expect(sections.slice(webhooks - 1, webhooks + 2)).toEqual([
      'Notifications',
      'Webhooks',
      'Appearance',
    ]);
  });

  it('gives the Webhooks section the profile tier', async () => {
    spy.fetchProfileResult = proUserProfile();

    renderSettingsPage(spy);

    expect(await screen.findByLabelText('Webhook URL')).toBeInTheDocument();
  });
});
