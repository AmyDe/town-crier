import type { BillingRepository } from '../../../../domain/ports/billing-repository';
import type { BillingPlan, BillingStatus } from '../../../../domain/types';

export class SpyBillingRepository implements BillingRepository {
  getStatusCalls = 0;
  getStatusResult: BillingStatus = { available: true, lastCheckoutOutcome: null, trialAvailable: true };
  getStatusError: Error | null = null;
  getStatusPending = false;

  getStatus(): Promise<BillingStatus> {
    this.getStatusCalls++;
    if (this.getStatusPending) return new Promise(() => {});
    if (this.getStatusError) return Promise.reject(this.getStatusError);
    return Promise.resolve(this.getStatusResult);
  }

  createCheckoutCalls: BillingPlan[] = [];
  createCheckoutResult = { url: 'https://checkout.stripe.com/c/1' };
  createCheckoutError: Error | null = null;
  createCheckoutPending = false;

  createCheckout(plan: BillingPlan): Promise<{ url: string }> {
    this.createCheckoutCalls.push(plan);
    if (this.createCheckoutPending) return new Promise(() => {});
    if (this.createCheckoutError) return Promise.reject(this.createCheckoutError);
    return Promise.resolve(this.createCheckoutResult);
  }

  createPortalCalls = 0;
  createPortalResult = { url: 'https://billing.stripe.com/p/1' };
  createPortalError: Error | null = null;

  createPortal(): Promise<{ url: string }> {
    this.createPortalCalls++;
    if (this.createPortalError) return Promise.reject(this.createPortalError);
    return Promise.resolve(this.createPortalResult);
  }
}
