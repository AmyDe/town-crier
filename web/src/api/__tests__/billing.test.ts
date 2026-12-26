import { describe, it, expect } from 'vitest';
import { ApiRequestError, createApiClient } from '../client';
import { billingApi } from '../billing';

interface Call {
  url: string;
  method: string | undefined;
  body: string | undefined;
}

function clientReturning(status: number, body: unknown) {
  const calls: Call[] = [];
  const client = createApiClient('https://api.test', async () => 'token', async (input, init) => {
    calls.push({ url: String(input), method: init?.method, body: init?.body as string | undefined });
    return new Response(JSON.stringify(body), { status });
  });
  return { api: billingApi(client), calls };
}

describe('billingApi', () => {
  it('reads the billing status', async () => {
    const { api, calls } = clientReturning(200, { available: true, lastCheckoutOutcome: null, trialAvailable: true });

    expect(await api.getStatus()).toEqual({ available: true, lastCheckoutOutcome: null, trialAvailable: true });
    expect(calls).toEqual([{ url: 'https://api.test/v1/billing/status', method: 'GET', body: undefined }]);
  });

  it('posts the plan to checkout', async () => {
    const { api, calls } = clientReturning(200, { url: 'https://checkout.stripe.com/c/1' });

    expect(await api.createCheckout('pro_annual')).toEqual({ url: 'https://checkout.stripe.com/c/1' });
    expect(calls).toEqual([
      { url: 'https://api.test/v1/billing/checkout', method: 'POST', body: '{"plan":"pro_annual"}' },
    ]);
  });

  it('posts to the portal', async () => {
    const { api, calls } = clientReturning(200, { url: 'https://billing.stripe.com/p/1' });

    expect(await api.createPortal()).toEqual({ url: 'https://billing.stripe.com/p/1' });
    expect(calls[0]).toMatchObject({ url: 'https://api.test/v1/billing/portal', method: 'POST' });
  });

  it('keeps the error body so a 409 can name the source', async () => {
    const { api } = clientReturning(409, { code: 'already_subscribed', source: 'apple' });

    const error = await api.createCheckout('pro_monthly').catch((err: unknown) => err);

    expect(error).toBeInstanceOf(ApiRequestError);
    expect((error as ApiRequestError).status).toBe(409);
    expect((error as ApiRequestError).body).toEqual({ code: 'already_subscribed', source: 'apple' });
  });
});
