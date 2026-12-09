import { render, screen, within } from '@testing-library/react';
import { describe, it, expect } from 'vitest';
import { appStoreUrl } from '../../../config/links';
import { Pricing } from '../Pricing';
import { FEATURES, TIERS } from '../plans';

describe('Pricing', () => {
  it('renders a section with id="pricing"', () => {
    const { container } = render(<Pricing />);

    const section = container.querySelector('section#pricing');
    expect(section).toBeInTheDocument();
  });

  it('sizes the subgrid rows from the feature list', () => {
    const { container } = render(<Pricing />);

    const grid = container.querySelector('section#pricing article')?.parentElement;
    expect(grid?.style.getPropertyValue('--feature-rows')).toBe(String(FEATURES.length));
    expect(grid?.style.getPropertyValue('--card-rows')).toBe(String(FEATURES.length + 2));
  });

  it('renders three pricing cards', () => {
    render(<Pricing />);

    const cards = screen.getAllByRole('article');
    expect(cards).toHaveLength(3);
  });

  it('renders Free tier with correct name and price', () => {
    render(<Pricing />);

    expect(screen.getByText('Free')).toBeInTheDocument();
    expect(screen.getByText('£0')).toBeInTheDocument();
  });

  it('renders Personal tier with correct name and price', () => {
    render(<Pricing />);

    expect(screen.getByText('Personal')).toBeInTheDocument();
    expect(screen.getByText('£1.99')).toBeInTheDocument();
  });

  it('renders Pro tier with correct name and price', () => {
    render(<Pricing />);

    expect(screen.getByText('Pro')).toBeInTheDocument();
    expect(screen.getByText('£4.99')).toBeInTheDocument();
    expect(screen.queryByText('£5.99')).not.toBeInTheDocument();
  });

  it('sums up the yearly and lifetime prices in one line on the Pro card', () => {
    render(<Pricing />);

    const cards = screen.getAllByRole('article');
    const proCard = cards.find((card) => within(card).queryByText('Pro'));
    expect(proCard).toBeDefined();

    expect(
      within(proCard!).getByText(
        '7-day free trial. Or £29.99 a year, or £69.99 once, in the iOS app.',
      ),
    ).toBeInTheDocument();
  });

  it('keeps the Pro summary line in step with every alternative Pro price', () => {
    const pro = TIERS.find((tier) => tier.name === 'Pro');
    expect(pro?.altPrices?.length).toBeGreaterThan(0);

    for (const alt of pro!.altPrices!) {
      expect(pro!.tagline).toContain(alt.amount);
    }
  });

  it('mentions the iOS app only on the Pro card', () => {
    render(<Pricing />);

    expect(screen.getAllByText(/in the iOS app/i)).toHaveLength(1);
  });

  it('shows "Free for good." on the Free card', () => {
    render(<Pricing />);

    const cards = screen.getAllByRole('article');
    const freeCard = cards.find((card) => within(card).queryByText('Free'));
    expect(within(freeCard!).getByText('Free for good.')).toBeInTheDocument();
  });

  it('shows "per month" text for paid tiers', () => {
    render(<Pricing />);

    const perMonthTexts = screen.getAllByText('/mo');
    expect(perMonthTexts).toHaveLength(2);
  });

  it('labels each paid tier with its persona instead of recommending one', () => {
    render(<Pricing />);

    const cards = screen.getAllByRole('article');
    const cardFor = (tier: string) => cards.find((c) => within(c).queryByText(tier))!;

    expect(screen.queryByText('Recommended')).not.toBeInTheDocument();
    expect(within(cardFor('Personal')).getByText('For neighbours')).toBeInTheDocument();
    expect(within(cardFor('Pro')).getByText('For trades')).toBeInTheDocument();
    expect(within(cardFor('Free')).queryByText(/^For /)).not.toBeInTheDocument();
  });

  it('advertises the 7-day free trial on both paid tiers', () => {
    render(<Pricing />);

    const cards = screen.getAllByRole('article');
    const cardFor = (tier: string) => cards.find((c) => within(c).queryByText(tier))!;

    expect(within(cardFor('Personal')).getByText(/7-day free trial/)).toBeInTheDocument();
    expect(within(cardFor('Pro')).getByText(/7-day free trial/)).toBeInTheDocument();
    expect(within(cardFor('Free')).queryByText(/free trial/i)).not.toBeInTheDocument();
  });
  it('shows Personal watch zone quota as 3 (matching EntitlementMap)', () => {
    render(<Pricing />);

    const cards = screen.getAllByRole('article');
    const personalCard = cards.find((card) => within(card).queryByText('Personal'));
    expect(personalCard).toBeDefined();

    const watchZoneRow = within(personalCard!).getByText('Watch Zones').closest('li');
    expect(watchZoneRow).toBeDefined();
    expect(within(watchZoneRow!).getByText('3')).toBeInTheDocument();
  });

  it('renders feature rows with label/value pairs', () => {
    render(<Pricing />);

    expect(screen.getAllByText('Watch Zones')).toHaveLength(3);
    expect(screen.getAllByText('Radius')).toHaveLength(3);
    expect(screen.getAllByText('Custom Shapes')).toHaveLength(3);
    expect(screen.getAllByText('Notifications')).toHaveLength(3);
  });

  it('lists application filters as a Pro-only feature', () => {
    render(<Pricing />);

    const cards = screen.getAllByRole('article');
    const valueFor = (tier: string) => {
      const card = cards.find((c) => within(c).queryByText(tier));
      const row = within(card!).getByText('Trade filters').closest('li');
      return within(row!).getByText(/^(Yes|No)$/).textContent;
    };

    expect(valueFor('Free')).toBe('No');
    expect(valueFor('Personal')).toBe('No');
    expect(valueFor('Pro')).toBe('Yes');
  });

  it('does not list search or history as tier features', () => {
    render(<Pricing />);

    expect(screen.queryByText('Search')).not.toBeInTheDocument();
    expect(screen.queryByText('Historical Data')).not.toBeInTheDocument();
  });

  it('shows the radius each tier allows (matching WatchZoneLimits)', () => {
    render(<Pricing />);

    const cards = screen.getAllByRole('article');
    const radiusFor = (tier: string) => {
      const card = cards.find((c) => within(c).queryByText(tier));
      return within(card!).getByText('Radius').closest('li');
    };

    expect(within(radiusFor('Free')!).getByText('2km')).toBeInTheDocument();
    expect(within(radiusFor('Personal')!).getByText('5km')).toBeInTheDocument();
    expect(within(radiusFor('Pro')!).getByText('10km')).toBeInTheDocument();
  });

  it('shows custom shapes as circle only on Free and available on Personal and Pro', () => {
    render(<Pricing />);

    const cards = screen.getAllByRole('article');
    const freeCard = cards.find((card) => within(card).queryByText('Free'));
    const personalCard = cards.find((card) => within(card).queryByText('Personal'));
    const proCard = cards.find((card) => within(card).queryByText('Pro'));
    expect(freeCard).toBeDefined();
    expect(personalCard).toBeDefined();
    expect(proCard).toBeDefined();

    const freeRow = within(freeCard!).getByText('Custom Shapes').closest('li');
    const personalRow = within(personalCard!).getByText('Custom Shapes').closest('li');
    const proRow = within(proCard!).getByText('Custom Shapes').closest('li');
    expect(freeRow).toBeDefined();
    expect(personalRow).toBeDefined();
    expect(proRow).toBeDefined();

    expect(within(freeRow!).getByText('Circle only')).toBeInTheDocument();
    expect(within(personalRow!).getByText('Yes')).toBeInTheDocument();
    expect(within(proRow!).getByText('Yes')).toBeInTheDocument();
  });

  it('renders a section heading', () => {
    render(<Pricing />);

    expect(
      screen.getByRole('heading', { name: /pricing/i }),
    ).toBeInTheDocument();
  });

  it('gives every card exactly one App Store button', () => {
    render(<Pricing />);

    const cards = screen.getAllByRole('article');
    const expected: Record<string, string> = {
      Free: 'Get the app',
      Personal: 'Start your trial',
      Pro: 'Start your trial',
    };

    for (const [tier, label] of Object.entries(expected)) {
      const card = cards.find((c) => within(c).queryByText(tier));
      const links = within(card!).getAllByRole('link');
      expect(links).toHaveLength(1);
      expect(links[0]).toHaveAccessibleName(label);
      expect(links[0]).toHaveAttribute('href', appStoreUrl('web-pricing'));
    }
  });

  it('marks both paid tier buttons as primary', () => {
    const primary = TIERS.filter((tier) => tier.cta.variant === 'primary');
    expect(primary.map((tier) => tier.name)).toEqual(['Personal', 'Pro']);
  });

  it('offers webhooks on Pro only', () => {
    render(<Pricing />);

    const cards = screen.getAllByRole('article');
    const webhooksFor = (tier: string) => {
      const card = cards.find((c) => within(c).queryByText(tier));
      return within(card!).getByText('Webhooks (JSON, Slack or Discord)').closest('li');
    };

    expect(within(webhooksFor('Free')!).getByText('No')).toBeInTheDocument();
    expect(within(webhooksFor('Personal')!).getByText('No')).toBeInTheDocument();
    expect(within(webhooksFor('Pro')!).getByText('Yes')).toBeInTheDocument();
  });
});
