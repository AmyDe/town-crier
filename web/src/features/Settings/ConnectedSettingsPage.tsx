import { useCallback, useMemo } from 'react';
import { useAuth0 } from '@auth0/auth0-react';
import { useApiClient } from '../../api/useApiClient';
import { useAccessToken } from '../../auth/useAccessToken';
import { ApiSettingsRepository } from './ApiSettingsRepository';
import { ApiWebhookRepository } from './ApiWebhookRepository';
import { SettingsPage } from './SettingsPage';
import { billingApi } from '../../api/billing';
import { createRedeemOfferCodeClient } from '../offerCode/api/redeemOfferCode';

const API_BASE_URL = import.meta.env.VITE_API_BASE_URL as string || 'http://localhost:5000';

export function ConnectedSettingsPage() {
  const client = useApiClient();
  const { getAccessTokenSilently } = useAuth0();
  const getAccessToken = useAccessToken();

  const repository = useMemo(
    () => new ApiSettingsRepository(client, API_BASE_URL, getAccessToken),
    [client, getAccessToken],
  );

  const webhookRepository = useMemo(() => new ApiWebhookRepository(client), [client]);

  const billingRepository = useMemo(() => billingApi(client), [client]);

  const redeemOfferCodeClient = useMemo(
    () => createRedeemOfferCodeClient(getAccessToken, API_BASE_URL),
    [getAccessToken],
  );

  // Drop Auth0's cached token so the next request carries the new subscription_tier claim.
  const refreshTierClaim = useCallback(async () => {
    try {
      await getAccessTokenSilently({ cacheMode: 'off' });
    } catch {
      // Best effort: tier-gated UI only lags until the next natural token refresh.
    }
  }, [getAccessTokenSilently]);

  return (
    <SettingsPage
      repository={repository}
      webhookRepository={webhookRepository}
      redeemOfferCodeClient={redeemOfferCodeClient}
      onRedeemSuccess={refreshTierClaim}
      billingRepository={billingRepository}
      onPlanChange={refreshTierClaim}
    />
  );
}
