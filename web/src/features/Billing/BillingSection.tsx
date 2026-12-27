import { useEffect, useRef } from 'react';
import type { BillingPlan, ScheduledPlanChange, UserProfile } from '../../domain/types';
import { PlanPicker } from './PlanPicker';
import { sourceTraits, type Seller } from './sourceTraits';
import type { BillingActionError, CheckoutResult, useBilling } from './useBilling';
import styles from './BillingSection.module.css';

const APP_STORE_MESSAGE =
  "You pay through the App Store. To change plan, open Town Crier on your iPhone. To cancel, use your iPhone's subscription settings.";
const GOOGLE_PLAY_MESSAGE =
  'You pay through Google Play. To change plan, open Town Crier on your Android phone. To cancel, use your subscriptions in Google Play.';
const ELSEWHERE_MESSAGE =
  'You pay for this plan somewhere else. To change or cancel it, use the place where you subscribed.';

interface SellerCopy {
  /** Present only for a seller that takes recurring payments, so its plans renew and can fail to. */
  readonly failedPaymentFix?: string;
  /** Present when the plan can only be managed away from this website. */
  readonly notice?: string;
  readonly link?: { readonly href: string; readonly text: string };
}

const SELLERS: Record<Seller, SellerCopy> = {
  apple: {
    failedPaymentFix: "Update your payment method in your iPhone's subscription settings.",
    notice: APP_STORE_MESSAGE,
    link: { href: 'https://apps.apple.com/account/subscriptions', text: 'Manage your App Store subscriptions' },
  },
  google: {
    failedPaymentFix: 'Update your payment method in Google Play.',
    notice: GOOGLE_PLAY_MESSAGE,
    link: { href: 'https://play.google.com/store/account/subscriptions', text: 'Manage your Google Play subscriptions' },
  },
  stripe: { failedPaymentFix: 'Update your card in Manage billing.' },
  town_crier: {},
  elsewhere: { notice: ELSEWHERE_MESSAGE },
};

// Admin and offer-code grants without a real end date are stored as far in the future as 2099.
const OPEN_ENDED_YEAR = 2099;

const DATE_FORMAT = new Intl.DateTimeFormat('en-GB', {
  day: 'numeric',
  month: 'long',
  year: 'numeric',
  timeZone: 'Europe/London',
});

const PLAN_LABELS: Partial<Record<BillingPlan, string>> = {
  personal_monthly: 'Personal, paid monthly',
  pro_monthly: 'Pro, paid monthly',
  pro_annual: 'Pro, paid yearly',
};

function planSummary(profile: UserProfile, source: string, change: ScheduledPlanChange | null): string {
  const { seller, lifetime } = sourceTraits(source);
  if (lifetime) return 'You have Pro Lifetime.';

  const summary = `You're on ${profile.tier}.`;
  const end = profile.subscriptionPeriodEnd ? new Date(profile.subscriptionPeriodEnd) : null;
  if (seller === 'elsewhere' || !end || end.getUTCFullYear() >= OPEN_ENDED_YEAR) return summary;

  const { failedPaymentFix } = SELLERS[seller];
  if (end.getTime() < Date.now() && failedPaymentFix) {
    return `${summary} Your last payment didn't go through. ${failedPaymentFix}`;
  }

  const renews = failedPaymentFix !== undefined && profile.subscriptionAutoRenew;
  const nextPlan = change && PLAN_LABELS[change.plan];
  if (renews && nextPlan) {
    return `${summary} You'll move to ${nextPlan}, on ${DATE_FORMAT.format(new Date(change.startsAt))}.`;
  }
  return `${summary} It ${renews ? 'renews' : 'ends'} on ${DATE_FORMAT.format(end)}.`;
}

function checkoutMessage(checkout: CheckoutResult, summary: string | null): string {
  switch (checkout.kind) {
    case 'checking':
      return 'Checking your payment.';
    case 'success':
      return summary ?? `You're on ${checkout.tier}.`;
    case 'rejected':
      return "Town Crier only takes UK cards, so we cancelled this purchase. If you were charged, we've refunded you in full.";
    case 'timeout':
      return "Payment received. Your plan will appear in a minute. Refresh this page if it doesn't.";
  }
}

function errorMessage(error: BillingActionError): string {
  switch (error.kind) {
    case 'app_store':
      return APP_STORE_MESSAGE;
    case 'google_play':
      return GOOGLE_PLAY_MESSAGE;
    case 'elsewhere':
      return ELSEWHERE_MESSAGE;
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
  const { trialAvailable, scheduledChange, checkout, isBusy, actionError, subscribe, manage } = billing;
  const statusRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (checkout && checkout.kind !== 'checking') statusRef.current?.focus();
  }, [checkout]);

  const source = profile.tier === 'Free' ? null : profile.subscriptionSource;
  if (source === undefined) return null;

  const traits = source === null ? null : sourceTraits(source);
  const hasPortal = traits?.seller === 'stripe';
  const lifetime = traits?.lifetime === true;
  const inStore = traits?.seller === 'apple' || traits?.seller === 'google';
  const renewsInStore = inStore && !lifetime && profile.subscriptionAutoRenew === true;
  const managedAway =
    traits && (renewsInStore || traits.seller === 'elsewhere') ? SELLERS[traits.seller] : null;
  const awaitingPlan = checkout !== null && checkout.kind !== 'rejected';
  const canBuy = !awaitingPlan && !hasPortal && !lifetime && !managedAway;
  const summary = source === null ? null : planSummary(profile, source, scheduledChange);
  const showSummary = summary !== null && checkout?.kind !== 'success';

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
          {checkout && <p className={styles.text}>{checkoutMessage(checkout, summary)}</p>}
        </div>
        {showSummary && <p className={styles.text}>{summary}</p>}
        {managedAway && <p className={styles.text}>{managedAway.notice}</p>}
        {managedAway?.link && (
          <a className={styles.link} href={managedAway.link.href}>
            {managedAway.link.text}
          </a>
        )}
        {hasPortal && manageButton}
        {canBuy && (
          <PlanPicker
            proOnly={(source === 'offer_code' || source === 'admin') && profile.tier === 'Pro'}
            trialAvailable={trialAvailable}
            disabled={isBusy}
            onSubscribe={(plan) => void subscribe(plan)}
          />
        )}
        {actionError && errorMessage(actionError) !== managedAway?.notice && (
          <>
            <p role="alert" className={styles.error}>{errorMessage(actionError)}</p>
            {actionError.kind === 'website' && !hasPortal && manageButton}
          </>
        )}
      </div>
    </section>
  );
}
