export interface Feature {
  label: string;
  free: string;
  personal: string;
  pro: string;
}

export const FEATURES: Feature[] = [
  { label: 'Watch Zones', free: '1', personal: '3', pro: 'Unlimited' },
  { label: 'Radius', free: '2km', personal: '5km', pro: '10km' },
  { label: 'Custom Shapes', free: 'Circle only', personal: 'Yes', pro: 'Yes' },
  { label: 'Notifications', free: 'Weekly digest', personal: 'Instant', pro: 'Instant' },
  { label: 'Optionally filter alerts to your trade', free: 'No', personal: 'No', pro: 'Yes' },
  { label: 'Webhooks (JSON, Slack or Discord)', free: 'No', personal: 'No', pro: 'Yes' },
];

export interface AltPrice {
  amount: string;
  period: string;
}

export interface TierCta {
  label: string;
  variant: 'primary' | 'secondary';
}

export interface Tier {
  name: string;
  price: string;
  period?: string;
  recommended?: boolean;
  tagline: string;
  altPrices?: AltPrice[];
  cta: TierCta;
}

export const TIERS: Tier[] = [
  {
    name: 'Free',
    price: '£0',
    tagline: 'Free for good.',
    cta: { label: 'Get the app', variant: 'secondary' },
  },
  {
    name: 'Personal',
    price: '£1.99',
    period: '/mo',
    recommended: true,
    tagline: '7-day free trial',
    cta: { label: 'Start your trial', variant: 'primary' },
  },
  {
    name: 'Pro',
    price: '£4.99',
    period: '/mo',
    altPrices: [
      { amount: '£29.99', period: '/yr' },
      { amount: '£69.99', period: 'once, for life' },
    ],
    tagline: 'Or £29.99 a year, or £69.99 once. Both in the iOS app.',
    cta: { label: 'Get Pro', variant: 'secondary' },
  },
];
