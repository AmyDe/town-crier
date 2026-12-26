import type { UserProfile } from '../../domain/types';
import { sourceTraits } from './sourceTraits';

/** What deleting the account does to the plan the user pays for, or null when there is nothing to warn about. */
export function deletionWarning(profile: UserProfile): string | null {
  if (profile.tier === 'Free' || !profile.subscriptionSource) return null;

  const { seller, lifetime } = sourceTraits(profile.subscriptionSource);
  if (lifetime) {
    return seller === 'stripe' ? "You'll lose Pro for life, and we won't refund it." : null;
  }

  switch (seller) {
    case 'stripe':
      return "Your website subscription ends straight away, without a refund. If you're due one, email support@towncrierapp.uk before you delete.";
    case 'apple':
      return profile.subscriptionAutoRenew
        ? "This doesn't cancel your App Store subscription. Cancel it with Apple first, or you'll keep paying."
        : null;
    case 'google':
      return profile.subscriptionAutoRenew
        ? "This doesn't cancel your Google Play subscription. Cancel it in Google Play first, or you'll keep paying."
        : null;
    case 'elsewhere':
      return "This doesn't cancel a subscription you pay for somewhere else. Cancel it there first, or you'll keep paying.";
    case 'town_crier':
      return null;
  }
}
