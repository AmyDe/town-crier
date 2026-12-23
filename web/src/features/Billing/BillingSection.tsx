import { useEffect, useRef } from 'react';
import type { UserProfile } from '../../domain/types';
import { PlanPicker } from './PlanPicker';
import type { BillingActionError, CheckoutResult, useBilling } from './useBilling';
import styles from './BillingSection.module.css';

const APP_STORE_MESSAGE =
  "You pay through the App Store. To change plan, open Town Crier on your iPhone. To cancel, use your iPhone's subscription settings.";

// Admin and offer-code grants without a real end date are stored as far in the future as 2099.
const OPEN_ENDED_YEAR = 2099;

const DATE_FORMAT = new Intl.DateTimeFormat('en-GB', {
  day: 'numeric',
  month: 'long',
  year: 'numeric',
  timeZone: 'Europe/London',
});

function planSummary(profile: UserProfile): string {
  const source = profile.subscriptionSource;
  if (source === 'apple_lifetime' || source === 'stripe_lifetime') {
    return 'You have Pro for life.';
  }

  const summary = `You're on ${profile.tier}.`;
  const end = profile.subscriptionPeriodEnd ? new Date(profile.subscriptionPeriodEnd) : null;
  if (!end || end.getUTCFullYear() >= OPEN_ENDED_YEAR) return summary;

  if (end.getTime() < Date.now() && (source === 'apple' || source === 'stripe')) {
    const fix =
      source === 'stripe'
        ? 'Update your card in Manage billing.'
        : "Update your payment method in your iPhone's subscription settings.";
    return `${summary} Your last payment didn't go through. ${fix}`;
  }

  const renews = (source === 'apple' || source === 'stripe') && profile.subscriptionAutoRenew;
  return `${summary} It ${renews ? 'renews' : 'ends'} on ${DATE_FORMAT.format(end)}.`;
}

function checkoutMessage(checkout: CheckoutResult): string {
  switch (checkout.kind) {
    case 'checking':
      return 'Checking your payment.';
    case 'success':
      return `You're on ${checkout.tier}.`;
    case 'rejected':
      return "Town Crier only takes UK cards, so we've refunded you in full.";
    case 'timeout':
      return "Payment received. Your plan will appear in a minute. Refresh this page if it doesn't.";
  }
}

function errorMessage(error: BillingActionError): string {
  switch (error.kind) {
    case 'app_store':
      return APP_STORE_MESSAGE;
    case 'website':
      return 'You already have a subscription through this website.';
    case 'retry':
      return "We couldn't open the payment page. Try again in a moment.";
  }
}

interface Props {
  profile: UserProfile;
  billing: ReturnType<typeof useBilling>;
}

export function BillingSection({ profile, billing }: Props) {
  const { checkout, isBusy, actionError, subscribe, manage } = billing;
  const statusRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (checkout && checkout.kind !== 'checking') statusRef.current?.focus();
  }, [checkout]);

  const source = profile.tier === 'Free' ? null : profile.subscriptionSource;
  if (source === undefined) return null;

  const hasPortal = source === 'stripe' || source === 'stripe_lifetime';
  const renewsWithApple = source === 'apple' && profile.subscriptionAutoRenew === true;
  const awaitingPlan = checkout !== null && checkout.kind !== 'rejected';
  const canBuy =
    !awaitingPlan && !hasPortal && !renewsWithApple && source !== 'apple_lifetime';
  const showSummary = source !== null && checkout?.kind !== 'success';
  const stateSaysIt = actionError?.kind === 'app_store' && renewsWithApple;

  const manageButton = (
    <button type="button" className={styles.secondaryButton} disabled={isBusy} onClick={() => void manage()}>
      Manage billing
    </button>
  );

  return (
    <section className={styles.section} aria-labelledby="billing-heading">
      <h2 id="billing-heading" className={styles.title}>Billing</h2>
      <div className={styles.card}>
        <div ref={statusRef} tabIndex={-1} aria-live="polite" className={styles.status}>
          {checkout && <p className={styles.text}>{checkoutMessage(checkout)}</p>}
        </div>
        {showSummary && <p className={styles.text}>{planSummary(profile)}</p>}
        {renewsWithApple && (
          <>
            <p className={styles.text}>{APP_STORE_MESSAGE}</p>
            <a className={styles.link} href="https://apps.apple.com/account/subscriptions">
              Manage your App Store subscriptions
            </a>
          </>
        )}
        {hasPortal && manageButton}
        {canBuy && (
          <PlanPicker
            proOnly={(source === 'offer_code' || source === 'admin') && profile.tier === 'Pro'}
            disabled={isBusy}
            onSubscribe={(plan) => void subscribe(plan)}
          />
        )}
        {actionError && !stateSaysIt && (
          <>
            <p role="alert" className={styles.error}>{errorMessage(actionError)}</p>
            {actionError.kind === 'website' && !hasPortal && manageButton}
          </>
        )}
      </div>
    </section>
  );
}
