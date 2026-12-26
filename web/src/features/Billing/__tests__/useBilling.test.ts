import { renderHook, act } from '@testing-library/react';
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { useBilling } from '../useBilling';
import { SpyBillingRepository } from './spies/spy-billing-repository';
import { ApiRequestError } from '../../../api/client';
import type { UserProfile } from '../../../domain/types';
import { freeUserProfile, proUserProfile } from '../../Settings/__tests__/fixtures/user-profile.fixtures';

let repository: SpyBillingRepository;
let profiles: UserProfile[];
let fetchProfileCalls: number;
let applied: UserProfile[];
let redirects: string[];
let finished: number;

const fetchProfile = async () => {
  const next = profiles[Math.min(fetchProfileCalls, profiles.length - 1)]!;
  fetchProfileCalls++;
  return next;
};
const onProfile = (profile: UserProfile) => {
  applied.push(profile);
};
const onReturnHandled = () => {
  finished++;
};
const redirect = (url: string) => {
  redirects.push(url);
};

function render(returningFromCheckout = false) {
  return renderHook(() =>
    useBilling({ repository, returningFromCheckout, fetchProfile, onProfile, onReturnHandled, redirect }),
  );
}

const advance = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));

beforeEach(() => {
  vi.useFakeTimers();
  repository = new SpyBillingRepository();
  profiles = [freeUserProfile()];
  fetchProfileCalls = 0;
  applied = [];
  redirects = [];
  finished = 0;
});

afterEach(() => {
  vi.useRealTimers();
});

describe('useBilling availability', () => {
  it('is unavailable while the status loads', () => {
    repository.getStatusPending = true;

    expect(render().result.current.available).toBe(false);
  });

  it('is unavailable when the status call fails', async () => {
    repository.getStatusError = new Error('boom');
    const { result } = render();
    await advance(0);

    expect(result.current.available).toBe(false);
  });

  it('is available when the server says so', async () => {
    const { result } = render();
    await advance(0);

    expect(result.current.available).toBe(true);
  });
});

describe('useBilling actions', () => {
  it('sends the plan to checkout and redirects', async () => {
    const { result } = render();
    await act(() => result.current.subscribe('pro_annual'));

    expect(repository.createCheckoutCalls).toEqual(['pro_annual']);
    expect(redirects).toEqual(['https://checkout.stripe.com/c/1']);
    expect(result.current.isBusy).toBe(true);
  });

  it('ignores a second click while a request is in flight', async () => {
    repository.createCheckoutPending = true;
    const { result } = render();
    act(() => {
      void result.current.subscribe('pro_annual');
      void result.current.subscribe('pro_annual');
      void result.current.manage();
    });

    expect(repository.createCheckoutCalls).toHaveLength(1);
    expect(repository.createPortalCalls).toBe(0);
    expect(result.current.isBusy).toBe(true);
  });

  it('refuses a URL that is not https', async () => {
    repository.createCheckoutResult = { url: 'javascript:alert(1)' };
    const { result } = render();
    await act(() => result.current.subscribe('pro_monthly'));

    expect(redirects).toEqual([]);
    expect(result.current.actionError).toEqual({ kind: 'retry' });
    expect(result.current.isBusy).toBe(false);
  });

  it.each([
    ['apple', 'app_store'],
    ['apple_lifetime', 'app_store'],
    ['stripe', 'website'],
    ['stripe_lifetime', 'website'],
    ['google', 'google_play'],
    ['google_lifetime', 'google_play'],
    ['carrier_pigeon', 'elsewhere'],
    ['toString', 'elsewhere'],
    ['offer_code', 'retry'],
    ['admin', 'retry'],
  ])('reports a 409 from %s', async (source, kind) => {
    repository.createCheckoutError = new ApiRequestError(409, 'x', undefined, {
      code: 'already_subscribed',
      source,
    });
    const { result } = render();
    await act(() => result.current.subscribe('pro_monthly'));

    expect(result.current.actionError).toEqual({ kind });
  });

  it('reports a 503 as retryable', async () => {
    repository.createCheckoutError = new ApiRequestError(503, 'billing_unavailable');
    const { result } = render();
    await act(() => result.current.subscribe('pro_monthly'));

    expect(result.current.actionError).toEqual({ kind: 'retry' });
  });

  it('opens the portal', async () => {
    const { result } = render();
    await act(() => result.current.manage());

    expect(redirects).toEqual(['https://billing.stripe.com/p/1']);
  });

  it('reports a failed portal call as retryable', async () => {
    repository.createPortalError = new TypeError('Failed to fetch');
    const { result } = render();
    await act(() => result.current.manage());

    expect(result.current.actionError).toEqual({ kind: 'retry' });
  });
});

describe('useBilling checkout return', () => {
  it('does not poll when billing is unavailable', async () => {
    repository.getStatusResult = { available: false, lastCheckoutOutcome: null, trialAvailable: true };
    const { result } = render(true);
    await advance(40000);

    expect(fetchProfileCalls).toBe(0);
    expect(result.current.checkout).toBeNull();
    expect(finished).toBe(0);
  });

  it('polls every 2 seconds until the tier is paid', async () => {
    repository.getStatusResult = { available: true, lastCheckoutOutcome: 'active', trialAvailable: true };
    profiles = [freeUserProfile(), freeUserProfile(), proUserProfile()];
    const { result } = render(true);
    await advance(0);
    expect(result.current.checkout).toEqual({ kind: 'checking' });

    await advance(4000);

    expect(result.current.checkout).toEqual({ kind: 'success', tier: 'Pro' });
    expect(fetchProfileCalls).toBe(3);
    expect(applied.at(-1)?.tier).toBe('Pro');
    expect(finished).toBe(1);

    await advance(40000);
    expect(fetchProfileCalls).toBe(3);
  });

  it('does not report success for a paid tier before the checkout is active', async () => {
    repository.getStatusResult = { available: true, lastCheckoutOutcome: 'pending', trialAvailable: true };
    profiles = [freeUserProfile({ tier: 'Personal' })];
    const { result } = render(true);
    await advance(4000);
    expect(result.current.checkout).toEqual({ kind: 'checking' });

    repository.getStatusResult = { available: true, lastCheckoutOutcome: 'active', trialAvailable: true };
    profiles = [proUserProfile()];
    await advance(2000);

    expect(result.current.checkout).toEqual({ kind: 'success', tier: 'Pro' });
  });

  it('does not report success while there is no checkout outcome', async () => {
    profiles = [proUserProfile()];
    const { result } = render(true);
    await advance(6000);

    expect(result.current.checkout).toEqual({ kind: 'checking' });
  });

  it('gives up after 30 seconds', async () => {
    const { result } = render(true);
    await advance(0);
    await advance(30000);

    expect(result.current.checkout).toEqual({ kind: 'timeout' });
    expect(finished).toBe(1);

    const calls = fetchProfileCalls;
    await advance(20000);
    expect(fetchProfileCalls).toBe(calls);
  });

  it('reports a refunded non-UK card', async () => {
    repository.getStatusResult = { available: true, lastCheckoutOutcome: 'rejected_non_uk_card', trialAvailable: true };
    const { result } = render(true);
    await advance(0);

    expect(result.current.checkout).toEqual({ kind: 'rejected' });
    expect(finished).toBe(1);
  });

  it('carries on after a failed poll', async () => {
    profiles = [proUserProfile()];
    const { result } = render(true);
    await advance(0);
    repository.getStatusError = new Error('offline');
    await advance(2000);
    repository.getStatusError = null;
    repository.getStatusResult = { available: true, lastCheckoutOutcome: 'active', trialAvailable: true };
    await advance(2000);

    expect(result.current.checkout).toEqual({ kind: 'success', tier: 'Pro' });
  });

  it('stops polling on unmount', async () => {
    const { unmount } = render(true);
    await advance(2000);
    const calls = fetchProfileCalls;
    unmount();
    await advance(40000);

    expect(fetchProfileCalls).toBe(calls);
  });
});
