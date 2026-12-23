import type { ApiClient } from './client';
import type { BillingRepository } from '../domain/ports/billing-repository';
import type { BillingStatus } from '../domain/types';

export function billingApi(client: ApiClient): BillingRepository {
  return {
    getStatus: () => client.get<BillingStatus>('/v1/billing/status'),
    createCheckout: (plan) => client.post<{ url: string }>('/v1/billing/checkout', { plan }),
    createPortal: () => client.post<{ url: string }>('/v1/billing/portal'),
  };
}
