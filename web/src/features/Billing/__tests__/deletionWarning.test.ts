import { describe, it, expect } from 'vitest';
import type { SubscriptionSource, UserProfile } from '../../../domain/types';
import { freeUserProfile, proUserProfile } from '../../Settings/__tests__/fixtures/user-profile.fixtures';
import { deletionWarning } from '../deletionWarning';

describe('deletionWarning', () => {
  it.each<[string, Partial<UserProfile>, RegExp]>([
    ['a renewing website subscription', { subscriptionSource: 'stripe', subscriptionAutoRenew: true }, /website subscription ends straight away, without a refund.*email support@towncrierapp\.uk/],
    ['a cancelled website subscription with time left', { subscriptionSource: 'stripe', subscriptionAutoRenew: false }, /website subscription ends straight away/],
    ['website lifetime', { subscriptionSource: 'stripe_lifetime' }, /lose Pro Lifetime, and we won't refund it/],
    ['a renewing App Store subscription', { subscriptionSource: 'apple', subscriptionAutoRenew: true }, /doesn't cancel your App Store subscription/],
    ['a renewing Google Play subscription', { subscriptionSource: 'google', subscriptionAutoRenew: true }, /doesn't cancel your Google Play subscription/],
    ['a source this build does not know', { subscriptionSource: 'carrier_pigeon' as SubscriptionSource }, /somewhere else/],
  ])('warns about %s', (_, overrides, expected) => {
    expect(deletionWarning(proUserProfile(overrides))).toMatch(expected);
  });

  it.each<[string, UserProfile]>([
    ['a free account', freeUserProfile()],
    ['an API that sends no source', proUserProfile({ subscriptionSource: undefined })],
    ['a cancelled App Store subscription', proUserProfile({ subscriptionSource: 'apple', subscriptionAutoRenew: false })],
    ['App Store lifetime', proUserProfile({ subscriptionSource: 'apple_lifetime' })],
    ['an offer code', proUserProfile({ subscriptionSource: 'offer_code' })],
    ['a granted plan', proUserProfile({ subscriptionSource: 'admin' })],
  ])('has nothing to say for %s', (_, profile) => {
    expect(deletionWarning(profile)).toBeNull();
  });
});
