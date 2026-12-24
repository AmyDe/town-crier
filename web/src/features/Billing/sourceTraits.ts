import type { SubscriptionSource } from '../../domain/types';

export type Seller = 'apple' | 'google' | 'stripe' | 'town_crier' | 'elsewhere';

export interface SourceTraits {
  readonly seller: Seller;
  readonly lifetime: boolean;
}

const KNOWN_SOURCES: Record<SubscriptionSource, SourceTraits> = {
  apple: { seller: 'apple', lifetime: false },
  apple_lifetime: { seller: 'apple', lifetime: true },
  google: { seller: 'google', lifetime: false },
  google_lifetime: { seller: 'google', lifetime: true },
  stripe: { seller: 'stripe', lifetime: false },
  stripe_lifetime: { seller: 'stripe', lifetime: true },
  offer_code: { seller: 'town_crier', lifetime: false },
  admin: { seller: 'town_crier', lifetime: false },
};

function isKnown(source: string): source is SubscriptionSource {
  return Object.hasOwn(KNOWN_SOURCES, source);
}

/** A source from a newer server than this build has the seller `elsewhere`. */
export function sourceTraits(source: string): SourceTraits {
  return isKnown(source) ? KNOWN_SOURCES[source] : { seller: 'elsewhere', lifetime: false };
}
