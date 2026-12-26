import { useCallback, useEffect, useRef, useState } from 'react';
import { ApiRequestError } from '../../api/client';
import type { BillingRepository } from '../../domain/ports/billing-repository';
import type { BillingPlan, ScheduledPlanChange, SubscriptionTier, UserProfile } from '../../domain/types';
import { sourceTraits, type Seller } from './sourceTraits';

const POLL_INTERVAL_MS = 2000;
const POLL_LIMIT_MS = 30000;

export type BillingActionError =
  | { kind: 'app_store' }
  | { kind: 'google_play' }
  | { kind: 'website' }
  | { kind: 'elsewhere' }
  | { kind: 'retry' };

export type CheckoutResult =
  | { kind: 'checking' }
  | { kind: 'success'; tier: SubscriptionTier }
  | { kind: 'rejected' }
  | { kind: 'timeout' };

interface Options {
  repository: BillingRepository | undefined;
  returningFromCheckout: boolean;
  fetchProfile: () => Promise<UserProfile>;
  onProfile: (profile: UserProfile) => void;
  onReturnHandled: () => void;
  redirect: (url: string) => void;
}

function refusedBy(seller: Seller): BillingActionError {
  switch (seller) {
    case 'apple':
      return { kind: 'app_store' };
    case 'google':
      return { kind: 'google_play' };
    case 'stripe':
      return { kind: 'website' };
    case 'elsewhere':
      return { kind: 'elsewhere' };
    case 'town_crier':
      return { kind: 'retry' };
  }
}

function toActionError(err: unknown): BillingActionError {
  if (err instanceof ApiRequestError && err.status === 409) {
    const source = (err.body as { source?: unknown } | undefined)?.source;
    if (typeof source === 'string') return refusedBy(sourceTraits(source).seller);
  }
  return { kind: 'retry' };
}

export function useBilling({
  repository,
  returningFromCheckout,
  fetchProfile,
  onProfile,
  onReturnHandled,
  redirect,
}: Options) {
  const [available, setAvailable] = useState(false);
  const [trialAvailable, setTrialAvailable] = useState(false);
  const [scheduledChange, setScheduledChange] = useState<ScheduledPlanChange | null>(null);
  const [result, setResult] = useState<CheckoutResult | null>(null);
  const [isBusy, setIsBusy] = useState(false);
  const [actionError, setActionError] = useState<BillingActionError | null>(null);
  const inFlight = useRef(false);

  useEffect(() => {
    if (!repository) return;
    let cancelled = false;
    repository.getStatus().then(
      (status) => {
        if (cancelled) return;
        setAvailable(status.available);
        setTrialAvailable(status.trialAvailable);
        setScheduledChange(status.scheduledChange ?? null);
      },
      () => {},
    );
    return () => {
      cancelled = true;
    };
  }, [repository]);

  useEffect(() => {
    if (!repository || !available || !returningFromCheckout) return;
    let done = false;
    let timer: ReturnType<typeof setTimeout> | undefined;

    function finish(outcome: CheckoutResult) {
      done = true;
      clearTimeout(timer);
      clearTimeout(deadline);
      setResult(outcome);
      onReturnHandled();
    }

    const deadline = setTimeout(() => finish({ kind: 'timeout' }), POLL_LIMIT_MS);

    async function poll(billing: BillingRepository) {
      try {
        const [status, profile] = await Promise.all([billing.getStatus(), fetchProfile()]);
        if (done) return;
        onProfile(profile);
        setTrialAvailable(status.trialAvailable);
        // The tier alone is not proof: the user can have had a paid tier before this purchase.
        if (status.lastCheckoutOutcome === 'rejected_non_uk_card') {
          finish({ kind: 'rejected' });
          return;
        }
        if (status.lastCheckoutOutcome === 'active' && profile.tier !== 'Free') {
          finish({ kind: 'success', tier: profile.tier });
          return;
        }
      } catch {
        // A failed poll is retried until the deadline.
      }
      if (!done) timer = setTimeout(() => void poll(billing), POLL_INTERVAL_MS);
    }

    void poll(repository);

    return () => {
      done = true;
      clearTimeout(timer);
      clearTimeout(deadline);
    };
  }, [repository, available, returningFromCheckout, fetchProfile, onProfile, onReturnHandled]);

  // The back button can restore this page from the cache with the buttons still disabled.
  useEffect(() => {
    function reset(event: PageTransitionEvent) {
      if (!event.persisted) return;
      inFlight.current = false;
      setIsBusy(false);
    }
    window.addEventListener('pageshow', reset);
    return () => window.removeEventListener('pageshow', reset);
  }, []);

  const leaveFor = useCallback(
    async (getUrl: () => Promise<{ url: string }>) => {
      if (inFlight.current) return;
      inFlight.current = true;
      setIsBusy(true);
      setActionError(null);
      try {
        const { url } = await getUrl();
        if (new URL(url).protocol !== 'https:') throw new Error('Refusing a non-https URL');
        redirect(url);
      } catch (err) {
        const error = toActionError(err);
        setActionError(error);
        if (error.kind !== 'retry') {
          // Another subscription already covers the user, so the profile on the page is stale.
          try {
            onProfile(await fetchProfile());
          } catch {
            // The message still tells the user why checkout was refused.
          }
        }
        inFlight.current = false;
        setIsBusy(false);
      }
    },
    [redirect, fetchProfile, onProfile],
  );

  const subscribe = useCallback(
    async (plan: BillingPlan) => {
      if (repository) await leaveFor(() => repository.createCheckout(plan));
    },
    [repository, leaveFor],
  );

  const manage = useCallback(async () => {
    if (repository) await leaveFor(() => repository.createPortal());
  }, [repository, leaveFor]);

  const checkout: CheckoutResult | null =
    result ?? (available && returningFromCheckout ? { kind: 'checking' } : null);

  return { available, trialAvailable, scheduledChange, checkout, isBusy, actionError, subscribe, manage };
}
