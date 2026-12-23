import type { BillingPlan, BillingStatus } from '../types';

export interface BillingRepository {
  getStatus(): Promise<BillingStatus>;
  /** Rejects with status 409 when another subscription already covers the user. */
  createCheckout(plan: BillingPlan): Promise<{ url: string }>;
  createPortal(): Promise<{ url: string }>;
}
