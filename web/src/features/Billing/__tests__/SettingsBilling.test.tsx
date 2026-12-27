import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { MemoryRouter, useLocation } from 'react-router';
import { SettingsPage } from '../../Settings/SettingsPage';
import { SpySettingsRepository } from '../../Settings/__tests__/spies/spy-settings-repository';
import { SpyWebhookRepository } from '../../Settings/__tests__/spies/spy-webhook-repository';
import { freeUserProfile, proUserProfile } from '../../Settings/__tests__/fixtures/user-profile.fixtures';
import { AuthProvider } from '../../../auth/auth-context';
import { SpyAuthPort } from '../../../auth/__tests__/spies/spy-auth-port';
import { ApiRequestError } from '../../../api/client';
import type { SubscriptionSource, UserProfile } from '../../../domain/types';
import { SpyBillingRepository } from './spies/spy-billing-repository';

vi.mock('../../../hooks/useTheme', () => ({
  useTheme: () => ({ theme: 'light' as const, toggleTheme: () => {} }),
}));

let settings: SpySettingsRepository;
let billing: SpyBillingRepository;
let redirects: string[];
let planChanges: number;

function CurrentSearch() {
  return <output data-testid="search">{useLocation().search}</output>;
}

function renderPage({ url = '/settings', withBilling = true } = {}) {
  return render(
    <MemoryRouter initialEntries={[url]}>
      <AuthProvider value={new SpyAuthPort()}>
        <SettingsPage
          repository={settings}
          webhookRepository={new SpyWebhookRepository()}
          billingRepository={withBilling ? billing : undefined}
          onPlanChange={() => {
            planChanges++;
          }}
          redirect={(target) => redirects.push(target)}
        />
        <CurrentSearch />
      </AuthProvider>
    </MemoryRouter>,
  );
}

async function renderBillingFor(overrides: Partial<UserProfile>) {
  settings.fetchProfileResult = proUserProfile(overrides);
  renderPage();
  await screen.findByRole('heading', { name: 'Billing' });
}

const subscribeButtons = () =>
  screen.queryAllByRole('button', { name: /^(subscribe|buy)/i }).map((b) => b.getAttribute('aria-label'));

const ALL_PLANS = [
  'Subscribe to Personal, monthly',
  'Subscribe to Pro, monthly',
  'Subscribe to Pro, yearly',
  'Buy Pro Lifetime',
];
const PRO_PLANS = ALL_PLANS.slice(1);

const GOOGLE_NOTICE =
  'You pay through Google Play. To change plan, open Town Crier on your Android phone. To cancel, use your subscriptions in Google Play.';
const ELSEWHERE_NOTICE =
  'You pay for this plan somewhere else. To change or cancel it, use the place where you subscribed.';
const UNKNOWN_SOURCE = 'carrier_pigeon' as SubscriptionSource;

beforeEach(() => {
  settings = new SpySettingsRepository();
  billing = new SpyBillingRepository();
  redirects = [];
  planChanges = 0;
});

describe('Settings without billing', () => {
  // The Webhooks card loads its own data after its heading is already on the page.
  const settledPage = () =>
    screen.findByRole('heading', { name: 'Send your alerts to Slack, Discord or your own system' });

  async function markup(configure: () => void, withBilling: boolean) {
    configure();
    const { container, unmount } = renderPage({ withBilling });
    await settledPage();
    const html = container.innerHTML.replace(/(id|for|aria-\w+)="[^"]*"/g, '');
    unmount();
    return html;
  }

  it.each([
    ['unavailable', () => (billing.getStatusResult = { available: false, lastCheckoutOutcome: null, trialAvailable: true })],
    ['failing', () => (billing.getStatusError = new Error('boom'))],
    ['loading', () => (billing.getStatusPending = true)],
  ])('renders as before when the status is %s', async (_name, configure) => {
    const before = await markup(() => {}, false);

    expect(await markup(configure, true)).toBe(before);
  });

  it('ignores the checkout parameter when billing is unavailable', async () => {
    billing.getStatusResult = { available: false, lastCheckoutOutcome: null, trialAvailable: true };
    renderPage({ url: '/settings?checkout=success' });
    await settledPage();

    expect(screen.queryByRole('heading', { name: 'Billing' })).not.toBeInTheDocument();
    expect(screen.getByTestId('search')).toHaveTextContent('checkout=success');
  });
});

describe('Billing section', () => {
  it('offers every plan to a Free user', async () => {
    await renderBillingFor({ tier: 'Free', subscriptionSource: null });

    expect(subscribeButtons()).toEqual(ALL_PLANS);
    for (const price of ['£1.99 a month', '£4.99 a month', '£29.99 a year', '£69.99 once']) {
      expect(screen.getByText(price)).toBeInTheDocument();
    }
    expect(screen.getAllByText('New subscribers get 7 days free.')).toHaveLength(3);
    expect(screen.getByText('UK cards only.')).toBeInTheDocument();
  });

  it('does not offer the free days to someone who has had a trial', async () => {
    billing.getStatusResult = { available: true, lastCheckoutOutcome: null, trialAvailable: false };
    await renderBillingFor({ tier: 'Free', subscriptionSource: null });

    expect(subscribeButtons()).toEqual(ALL_PLANS);
    expect(screen.queryByText(/7 days free/i)).not.toBeInTheDocument();
  });

  it('shows a renewing web subscription with only Manage billing', async () => {
    await renderBillingFor({
      subscriptionSource: 'stripe',
      subscriptionAutoRenew: true,
      subscriptionPeriodEnd: '2098-01-01T00:00:00+00:00',
    });

    expect(screen.getByText("You're on Pro. It renews on 1 January 2098.")).toBeInTheDocument();
    expect(subscribeButtons()).toEqual([]);
    await userEvent.click(screen.getByRole('button', { name: 'Manage billing' }));
    expect(redirects).toEqual(['https://billing.stripe.com/p/1']);
  });

  it.each([
    ['personal_monthly', "You're on Pro. You'll move to Personal, paid monthly, on 2 January 2098."],
    ['pro_monthly', "You're on Pro. You'll move to Pro, paid monthly, on 2 January 2098."],
    ['pro_annual', "You're on Pro. You'll move to Pro, paid yearly, on 2 January 2098."],
  ] as const)('names a waiting change to %s', async (plan, summary) => {
    billing.getStatusResult = {
      available: true,
      lastCheckoutOutcome: null,
      trialAvailable: false,
      scheduledChange: { plan, startsAt: '2098-01-02T10:00:00+00:00' },
    };
    await renderBillingFor({
      subscriptionSource: 'stripe',
      subscriptionAutoRenew: true,
      subscriptionPeriodEnd: '2098-01-02T10:00:00+00:00',
    });

    expect(screen.getByText(summary)).toBeInTheDocument();
    expect(screen.queryByText(/renews on/i)).not.toBeInTheDocument();
  });

  it('puts a failed payment before a waiting change', async () => {
    billing.getStatusResult = {
      available: true,
      lastCheckoutOutcome: null,
      trialAvailable: false,
      scheduledChange: { plan: 'personal_monthly', startsAt: '2098-01-02T10:00:00+00:00' },
    };
    await renderBillingFor({
      subscriptionSource: 'stripe',
      subscriptionAutoRenew: true,
      subscriptionPeriodEnd: '2020-01-01T00:00:00+00:00',
    });

    expect(screen.getByText(/your last payment didn't go through/i)).toBeInTheDocument();
    expect(screen.queryByText(/you'll move to/i)).not.toBeInTheDocument();
  });

  it('shows an end date for a cancelled web subscription', async () => {
    await renderBillingFor({
      subscriptionSource: 'stripe',
      subscriptionAutoRenew: false,
      subscriptionPeriodEnd: '2098-07-11T12:00:00+00:00',
    });

    expect(screen.getByText("You're on Pro. It ends on 11 July 2098.")).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Manage billing' })).toBeInTheDocument();
    expect(subscribeButtons()).toEqual([]);
  });

  it.each(['stripe', 'apple'] as const)('reports a failed %s payment during grace', async (source) => {
    await renderBillingFor({
      subscriptionSource: source,
      subscriptionAutoRenew: true,
      subscriptionPeriodEnd: '2020-01-01T00:00:00+00:00',
    });

    expect(screen.getByText(/your last payment didn't go through/i)).toBeInTheDocument();
    expect(screen.queryByText(/renews on/i)).not.toBeInTheDocument();
  });

  it('keeps the web lifetime holder on Manage billing only', async () => {
    await renderBillingFor({ subscriptionSource: 'stripe_lifetime', subscriptionPeriodEnd: null });

    expect(screen.getByText('You have Pro Lifetime.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Manage billing' })).toBeInTheDocument();
    expect(subscribeButtons()).toEqual([]);
  });

  it('sends a renewing App Store subscriber to Apple', async () => {
    await renderBillingFor({
      subscriptionSource: 'apple',
      subscriptionAutoRenew: true,
      subscriptionPeriodEnd: '2098-07-11T12:00:00+00:00',
    });

    expect(screen.getByText(/you pay through the app store/i)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /manage your app store subscriptions/i })).toHaveAttribute(
      'href',
      'https://apps.apple.com/account/subscriptions',
    );
    expect(screen.queryByRole('button', { name: 'Manage billing' })).not.toBeInTheDocument();
    expect(subscribeButtons()).toEqual([]);
  });

  it('offers plans once an App Store subscription stops renewing', async () => {
    await renderBillingFor({
      subscriptionSource: 'apple',
      subscriptionAutoRenew: false,
      subscriptionPeriodEnd: '2098-07-11T12:00:00+00:00',
    });

    expect(screen.getByText("You're on Pro. It ends on 11 July 2098.")).toBeInTheDocument();
    expect(subscribeButtons()).toEqual(ALL_PLANS);
  });

  it('shows no buttons for App Store lifetime', async () => {
    await renderBillingFor({ subscriptionSource: 'apple_lifetime' });

    expect(screen.getByText('You have Pro Lifetime.')).toBeInTheDocument();
    expect(subscribeButtons()).toEqual([]);
    expect(screen.queryByRole('button', { name: 'Manage billing' })).not.toBeInTheDocument();
  });

  it.each(['offer_code', 'admin'] as const)('hides the far-future end date of a %s grant', async (source) => {
    await renderBillingFor({
      subscriptionSource: source,
      subscriptionPeriodEnd: '2099-12-31T00:00:00+00:00',
    });

    expect(screen.getByText("You're on Pro.")).toBeInTheDocument();
    expect(screen.queryByText(/2099/)).not.toBeInTheDocument();
    expect(subscribeButtons()).toEqual(PRO_PLANS);
  });

  it('offers a Personal offer-code user Personal and Pro', async () => {
    await renderBillingFor({
      tier: 'Personal',
      subscriptionSource: 'offer_code',
      subscriptionPeriodEnd: '2098-03-01T00:00:00+00:00',
    });

    expect(screen.getByText("You're on Personal. It ends on 1 March 2098.")).toBeInTheDocument();
    expect(subscribeButtons()).toEqual(ALL_PLANS);
  });

  it('sends a renewing Google Play subscriber to Google', async () => {
    await renderBillingFor({
      subscriptionSource: 'google',
      subscriptionAutoRenew: true,
      subscriptionPeriodEnd: '2098-07-11T12:00:00+00:00',
    });

    expect(screen.getByText("You're on Pro. It renews on 11 July 2098.")).toBeInTheDocument();
    expect(screen.getByText(GOOGLE_NOTICE)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Manage your Google Play subscriptions' })).toHaveAttribute(
      'href',
      'https://play.google.com/store/account/subscriptions',
    );
    expect(screen.queryByRole('button', { name: 'Manage billing' })).not.toBeInTheDocument();
    expect(subscribeButtons()).toEqual([]);
  });

  it('offers plans once a Google Play subscription stops renewing', async () => {
    await renderBillingFor({
      subscriptionSource: 'google',
      subscriptionAutoRenew: false,
      subscriptionPeriodEnd: '2098-07-11T12:00:00+00:00',
    });

    expect(screen.getByText("You're on Pro. It ends on 11 July 2098.")).toBeInTheDocument();
    expect(screen.queryByText(GOOGLE_NOTICE)).not.toBeInTheDocument();
    expect(subscribeButtons()).toEqual(ALL_PLANS);
  });

  it('asks a Google Play subscriber to fix a failed payment', async () => {
    await renderBillingFor({
      subscriptionSource: 'google',
      subscriptionAutoRenew: true,
      subscriptionPeriodEnd: '2020-01-01T00:00:00+00:00',
    });

    expect(
      screen.getByText(
        "You're on Pro. Your last payment didn't go through. Update your payment method in Google Play.",
      ),
    ).toBeInTheDocument();
    expect(subscribeButtons()).toEqual([]);
  });

  it('shows no buttons for Google Play lifetime', async () => {
    await renderBillingFor({ subscriptionSource: 'google_lifetime' });

    expect(screen.getByText('You have Pro Lifetime.')).toBeInTheDocument();
    expect(screen.queryByText(GOOGLE_NOTICE)).not.toBeInTheDocument();
    expect(subscribeButtons()).toEqual([]);
    expect(screen.queryByRole('button', { name: 'Manage billing' })).not.toBeInTheDocument();
  });

  it.each([
    ['renewing', true, '2098-07-11T12:00:00+00:00'],
    ['ending', false, '2098-07-11T12:00:00+00:00'],
    ['past its period end', true, '2020-01-01T00:00:00+00:00'],
  ])('treats an unknown source that is %s as paid elsewhere', async (_name, autoRenew, end) => {
    await renderBillingFor({
      subscriptionSource: UNKNOWN_SOURCE,
      subscriptionAutoRenew: autoRenew,
      subscriptionPeriodEnd: end,
    });

    expect(screen.getByText("You're on Pro.")).toBeInTheDocument();
    expect(screen.getByText(ELSEWHERE_NOTICE)).toBeInTheDocument();
    expect(screen.queryByText(/renews on|ends on|last payment/i)).not.toBeInTheDocument();
    expect(subscribeButtons()).toEqual([]);
    expect(screen.queryByRole('button', { name: 'Manage billing' })).not.toBeInTheDocument();
    expect(screen.queryByRole('link', { name: /subscriptions/i })).not.toBeInTheDocument();
  });

  it('offers plans to a Free user whatever the source says', async () => {
    await renderBillingFor({ tier: 'Free', subscriptionSource: UNKNOWN_SOURCE });

    expect(subscribeButtons()).toEqual(ALL_PLANS);
  });

  it('redirects to checkout and disables the buttons', async () => {
    await renderBillingFor({ tier: 'Free', subscriptionSource: null });

    await userEvent.click(screen.getByRole('button', { name: 'Subscribe to Pro, yearly' }));

    expect(billing.createCheckoutCalls).toEqual(['pro_annual']);
    expect(redirects).toEqual(['https://checkout.stripe.com/c/1']);
    expect(screen.getByRole('button', { name: 'Subscribe to Pro, monthly' })).toBeDisabled();
  });

  it('shows the App Store message on an apple 409', async () => {
    billing.createCheckoutError = new ApiRequestError(409, 'x', undefined, { source: 'apple' });
    await renderBillingFor({ tier: 'Free', subscriptionSource: null });

    await userEvent.click(screen.getByRole('button', { name: 'Subscribe to Pro, monthly' }));

    expect(screen.getByRole('alert')).toHaveTextContent(/you pay through the app store/i);
  });

  it('offers Manage billing on a stripe 409', async () => {
    billing.createCheckoutError = new ApiRequestError(409, 'x', undefined, { source: 'stripe' });
    await renderBillingFor({ tier: 'Free', subscriptionSource: null });

    await userEvent.click(screen.getByRole('button', { name: 'Subscribe to Pro, monthly' }));
    await userEvent.click(screen.getByRole('button', { name: 'Manage billing' }));

    expect(billing.createPortalCalls).toBe(1);
  });

  async function subscribeAfterStateChanged(source: string, refetched: Partial<UserProfile>) {
    billing.createCheckoutError = new ApiRequestError(409, 'x', undefined, {
      code: 'already_subscribed',
      source,
    });
    await renderBillingFor({ tier: 'Free', subscriptionSource: null });
    settings.fetchProfileResult = proUserProfile({
      subscriptionAutoRenew: true,
      subscriptionPeriodEnd: '2098-07-11T12:00:00+00:00',
      ...refetched,
    });
    await userEvent.click(screen.getByRole('button', { name: 'Subscribe to Pro, monthly' }));
  }

  it('moves to the App Store state after an apple 409 and says so once', async () => {
    await subscribeAfterStateChanged('apple', { subscriptionSource: 'apple' });

    expect(screen.getByText("You're on Pro. It renews on 11 July 2098.")).toBeInTheDocument();
    expect(screen.getAllByText(/you pay through the app store/i)).toHaveLength(1);
    expect(subscribeButtons()).toEqual([]);
  });

  it('moves to the web subscription state after a stripe 409', async () => {
    await subscribeAfterStateChanged('stripe', { subscriptionSource: 'stripe' });

    expect(screen.getByRole('alert')).toHaveTextContent('You already have a subscription through this website.');
    expect(screen.getAllByRole('button', { name: 'Manage billing' })).toHaveLength(1);
    expect(subscribeButtons()).toEqual([]);
  });

  it.each([
    ['google', GOOGLE_NOTICE],
    ['google_lifetime', GOOGLE_NOTICE],
    ['carrier_pigeon', ELSEWHERE_NOTICE],
  ])('shows the matching notice on a 409 from %s', async (source, notice) => {
    billing.createCheckoutError = new ApiRequestError(409, 'x', undefined, { source });
    await renderBillingFor({ tier: 'Free', subscriptionSource: null });

    await userEvent.click(screen.getByRole('button', { name: 'Subscribe to Pro, monthly' }));

    expect(screen.getByRole('alert')).toHaveTextContent(notice);
  });

  it('moves to the Google Play state after a google 409 and says so once', async () => {
    await subscribeAfterStateChanged('google', { subscriptionSource: 'google' });

    expect(screen.getByText("You're on Pro. It renews on 11 July 2098.")).toBeInTheDocument();
    expect(screen.getAllByText(GOOGLE_NOTICE)).toHaveLength(1);
    expect(subscribeButtons()).toEqual([]);
  });

  it('moves to the paid elsewhere state after an unknown 409 and says so once', async () => {
    await subscribeAfterStateChanged('carrier_pigeon', { subscriptionSource: UNKNOWN_SOURCE });

    expect(screen.getAllByText(ELSEWHERE_NOTICE)).toHaveLength(1);
    expect(subscribeButtons()).toEqual([]);
  });

  it('keeps the message when the profile cannot be refetched', async () => {
    billing.createCheckoutError = new ApiRequestError(409, 'x', undefined, { source: 'apple' });
    await renderBillingFor({ tier: 'Free', subscriptionSource: null });
    settings.fetchProfileError = new Error('offline');

    await userEvent.click(screen.getByRole('button', { name: 'Subscribe to Pro, monthly' }));

    expect(screen.getByRole('alert')).toHaveTextContent(/you pay through the app store/i);
    expect(subscribeButtons()).toEqual(ALL_PLANS);
    expect(screen.getByRole('button', { name: 'Subscribe to Pro, monthly' })).toBeEnabled();
    expect(screen.queryByText(/offline/)).not.toBeInTheDocument();
  });

  it('shows a retryable message on a 503', async () => {
    billing.createCheckoutError = new ApiRequestError(503, 'billing_unavailable');
    await renderBillingFor({ tier: 'Free', subscriptionSource: null });

    await userEvent.click(screen.getByRole('button', { name: 'Subscribe to Pro, monthly' }));

    expect(screen.getByRole('alert')).toHaveTextContent("We couldn't open the payment page. Try again in a moment.");
  });
});

describe('Return from checkout', () => {
  it('confirms the plan, clears the parameter and refreshes the token', async () => {
    billing.getStatusResult = { available: true, lastCheckoutOutcome: 'active', trialAvailable: true };
    settings.fetchProfileResult = proUserProfile({
      subscriptionSource: 'stripe',
      subscriptionAutoRenew: true,
      subscriptionPeriodEnd: '2098-07-11T12:00:00+00:00',
    });
    renderPage({ url: '/settings?checkout=success' });

    await waitFor(() => expect(screen.getByTestId('search')).toHaveTextContent(/^$/));
    const message = screen.getByText("You're on Pro. It renews on 11 July 2098.");

    expect(message.closest('[aria-live="polite"]')).not.toBeNull();
    expect(message.closest('[aria-live="polite"]')).toHaveFocus();
    expect(planChanges).toBe(1);
  });

  it('names a lifetime purchase without a reload', async () => {
    billing.getStatusResult = { available: true, lastCheckoutOutcome: 'active', trialAvailable: true };
    settings.fetchProfileResult = proUserProfile({ subscriptionSource: 'stripe_lifetime', subscriptionPeriodEnd: null });
    renderPage({ url: '/settings?checkout=success' });

    await waitFor(() => expect(screen.getByTestId('search')).toHaveTextContent(/^$/));
    expect(screen.getByText('You have Pro Lifetime.')).toBeInTheDocument();
  });

  it('hides the plans while the payment is being checked', async () => {
    settings.fetchProfileResult = freeUserProfile({ subscriptionSource: null });
    renderPage({ url: '/settings?checkout=success' });

    expect(await screen.findByText('Checking your payment.')).toBeInTheDocument();
    expect(subscribeButtons()).toEqual([]);
  });

  it('explains a refunded non-UK card', async () => {
    billing.getStatusResult = { available: true, lastCheckoutOutcome: 'rejected_non_uk_card', trialAvailable: true };
    settings.fetchProfileResult = freeUserProfile({ subscriptionSource: null });
    renderPage({ url: '/settings?checkout=success' });

    expect(
      await screen.findByText("Town Crier only takes UK cards, so we cancelled this purchase. If you were charged, we've refunded you in full."),
    ).toBeInTheDocument();
    expect(subscribeButtons()).toEqual(ALL_PLANS);
  });

  it('says nothing after a cancelled checkout', async () => {
    settings.fetchProfileResult = freeUserProfile({ subscriptionSource: null });
    renderPage({ url: '/settings?checkout=cancelled' });
    await screen.findByRole('heading', { name: 'Billing' });

    expect(subscribeButtons()).toEqual(ALL_PLANS);
    expect(screen.queryByText(/checking your payment/i)).not.toBeInTheDocument();
  });
});
