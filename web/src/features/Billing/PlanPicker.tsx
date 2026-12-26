import type { BillingPlan, SubscriptionTier } from '../../domain/types';
import styles from './BillingSection.module.css';

interface Plan {
  readonly key: BillingPlan;
  readonly tier: Exclude<SubscriptionTier, 'Free'>;
  readonly name: string;
  readonly price: string;
  readonly oneOff?: boolean;
}

const PLANS: readonly Plan[] = [
  { key: 'personal_monthly', tier: 'Personal', name: 'Personal, monthly', price: '£1.99 a month' },
  { key: 'pro_monthly', tier: 'Pro', name: 'Pro, monthly', price: '£4.99 a month' },
  { key: 'pro_annual', tier: 'Pro', name: 'Pro, yearly', price: '£29.99 a year' },
  { key: 'pro_lifetime', tier: 'Pro', name: 'Pro for life', price: '£69.99 once', oneOff: true },
];

interface Props {
  proOnly: boolean;
  trialAvailable: boolean;
  disabled: boolean;
  onSubscribe: (plan: BillingPlan) => void;
}

export function PlanPicker({ proOnly, trialAvailable, disabled, onSubscribe }: Props) {
  return (
    <>
      <ul className={styles.plans}>
        {PLANS.filter((plan) => !proOnly || plan.tier === 'Pro').map((plan) => (
          <li key={plan.key} className={styles.plan}>
            <div>
              <h3 className={styles.planName}>{plan.name}</h3>
              <p className={styles.text}>{plan.price}</p>
              {trialAvailable && !plan.oneOff && <p className={styles.note}>New subscribers get 7 days free.</p>}
            </div>
            <button
              type="button"
              className={styles.primaryButton}
              aria-label={plan.oneOff ? `Buy ${plan.name}` : `Subscribe to ${plan.name}`}
              disabled={disabled}
              onClick={() => onSubscribe(plan.key)}
            >
              {plan.oneOff ? 'Buy' : 'Subscribe'}
            </button>
          </li>
        ))}
      </ul>
      <p className={styles.note}>UK cards only.</p>
    </>
  );
}
