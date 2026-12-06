import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { describe, it, expect, beforeEach } from 'vitest';
import { WatchZoneListPage } from '../WatchZoneListPage';
import { SpyWorkTagCatalog } from './spies/spy-work-tag-catalog';
import { resetWorkTagCatalogCache } from '../useWorkTagCatalog';
import { SpyWatchZoneRepository } from './spies/spy-watch-zone-repository';
import { aWatchZone, aSecondWatchZone, aWatchZoneBoundary } from './fixtures/watch-zone.fixtures';

function renderWithRouter(ui: React.ReactElement) {
  return render(<MemoryRouter>{ui}</MemoryRouter>);
}

describe('WatchZoneListPage', () => {
  let spy: SpyWatchZoneRepository;
  let workTagSpy: SpyWorkTagCatalog;

  beforeEach(() => {
    resetWorkTagCatalogCache();
    workTagSpy = new SpyWorkTagCatalog();
    spy = new SpyWatchZoneRepository();
  });

  it('renders zone cards with name and radius', async () => {
    spy.listResult = [aWatchZone(), aSecondWatchZone()];

    renderWithRouter(<WatchZoneListPage repository={spy} workTagCatalog={workTagSpy} />);

    expect(await screen.findByText('Home')).toBeInTheDocument();
    expect(screen.getByText('2 km')).toBeInTheDocument();
    expect(screen.getByText('Office')).toBeInTheDocument();
    expect(screen.getByText('5 km')).toBeInTheDocument();
  });

  it('renders a "Create Watch Zone" link', async () => {
    spy.listResult = [aWatchZone()];

    renderWithRouter(<WatchZoneListPage repository={spy} workTagCatalog={workTagSpy} />);

    await screen.findByText('Home');

    const link = screen.getByRole('link', { name: /create watch zone/i });
    expect(link).toHaveAttribute('href', '/watch-zones/new');
  });

  it('renders empty state when no zones exist', async () => {
    spy.listResult = [];

    renderWithRouter(<WatchZoneListPage repository={spy} workTagCatalog={workTagSpy} />);

    expect(await screen.findByText(/no watch zones yet/i)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /create your first watch zone/i })).toBeInTheDocument();
  });

  it('shows loading state', () => {
    spy.listResult = [];
    spy.list = () => new Promise(() => {});

    renderWithRouter(<WatchZoneListPage repository={spy} workTagCatalog={workTagSpy} />);

    expect(screen.getByRole('heading', { name: /watch zones/i })).toBeInTheDocument();
    expect(screen.getByText(/loading/i)).toBeInTheDocument();
  });

  it('shows error message on failure', async () => {
    spy.listError = new Error('Network unavailable');

    renderWithRouter(<WatchZoneListPage repository={spy} workTagCatalog={workTagSpy} />);

    expect(await screen.findByText('Network unavailable')).toBeInTheDocument();
  });

  it('deletes zone after confirmation', async () => {
    const user = userEvent.setup();
    spy.listResult = [aWatchZone(), aSecondWatchZone()];

    renderWithRouter(<WatchZoneListPage repository={spy} workTagCatalog={workTagSpy} />);

    await screen.findByText('Home');

    const deleteButtons = screen.getAllByRole('button', { name: /delete/i });
    await user.click(deleteButtons[0]!);

    expect(screen.getByRole('dialog')).toBeInTheDocument();
    expect(screen.getByText(/are you sure/i)).toBeInTheDocument();

    spy.listResult = [aSecondWatchZone()];
    await user.click(screen.getByRole('button', { name: /confirm/i }));

    expect(spy.deleteCalls).toEqual(['zone-1']);
  });

  it('renders edit links for each zone', async () => {
    spy.listResult = [aWatchZone()];

    renderWithRouter(<WatchZoneListPage repository={spy} workTagCatalog={workTagSpy} />);

    await screen.findByText('Home');

    const editLink = screen.getByRole('link', { name: /edit/i });
    expect(editLink).toHaveAttribute('href', '/watch-zones/zone-1');
  });

  it('renders a Paused badge when a zone is paused', async () => {
    spy.listResult = [aWatchZone({ paused: true })];

    renderWithRouter(<WatchZoneListPage repository={spy} workTagCatalog={workTagSpy} />);

    expect(await screen.findByText('Paused')).toBeInTheDocument();
  });

  it('pairs the Paused badge with a pause icon (colour is never the sole indicator)', async () => {
    spy.listResult = [aWatchZone({ paused: true })];

    renderWithRouter(<WatchZoneListPage repository={spy} workTagCatalog={workTagSpy} />);

    const badge = await screen.findByTestId('zone-paused-badge');
    expect(within(badge).getByTestId('pause-icon')).toBeInTheDocument();
  });

  it('keeps the data-testid and tooltip copy unchanged on the Paused badge', async () => {
    spy.listResult = [aWatchZone({ paused: true })];

    renderWithRouter(<WatchZoneListPage repository={spy} workTagCatalog={workTagSpy} />);

    const badge = await screen.findByTestId('zone-paused-badge');
    expect(badge).toHaveAttribute(
      'title',
      "This area is paused because it's over your plan's zone limit. Upgrade for more zones.",
    );
  });

  it('does not render a Paused badge when a zone is not paused', async () => {
    spy.listResult = [aWatchZone({ paused: false })];

    renderWithRouter(<WatchZoneListPage repository={spy} workTagCatalog={workTagSpy} />);

    await screen.findByText('Home');

    expect(screen.queryByText('Paused')).not.toBeInTheDocument();
  });

  it('rounds an unrounded floating-point radius to a clean km value', async () => {
    spy.listResult = [aWatchZone({ radiusMetres: 1999.279077563 })];

    renderWithRouter(<WatchZoneListPage repository={spy} workTagCatalog={workTagSpy} />);

    expect(await screen.findByText('2 km')).toBeInTheDocument();
    expect(screen.queryByText(/1\.999279077563/)).not.toBeInTheDocument();
  });

  it('shows "Custom shape" instead of a fabricated radius for a polygon zone', async () => {
    spy.listResult = [aWatchZone({ boundary: aWatchZoneBoundary() })];

    renderWithRouter(<WatchZoneListPage repository={spy} workTagCatalog={workTagSpy} />);

    expect(await screen.findByText('Custom shape')).toBeInTheDocument();
    expect(screen.queryByText(/km/)).not.toBeInTheDocument();
    expect(screen.queryByText(/\bm\b/)).not.toBeInTheDocument();
  });
  describe('work types line', () => {
    it('shows the summary line for a zone with a stored filter', async () => {
      spy.listResult = [aWatchZone({ workTagGroups: ['builders'], workTags: ['tree_work'] })];

      renderWithRouter(
        <WatchZoneListPage repository={spy} workTagCatalog={workTagSpy} tier="Pro" />,
      );

      expect(
        await screen.findByText('Types of work: Builders, Tree work'),
      ).toBeInTheDocument();
    });

    it('adds (off) for a non-Pro user', async () => {
      spy.listResult = [aWatchZone({ workTagGroups: ['builders'] })];

      renderWithRouter(
        <WatchZoneListPage repository={spy} workTagCatalog={workTagSpy} tier="Personal" />,
      );

      expect(await screen.findByText('Types of work: Builders (off)')).toBeInTheDocument();
    });

    it('shows no extra line for a zone without a filter', async () => {
      spy.listResult = [aWatchZone()];

      renderWithRouter(
        <WatchZoneListPage repository={spy} workTagCatalog={workTagSpy} tier="Pro" />,
      );

      await screen.findByText('Home');
      expect(screen.queryByText(/types of work/i)).not.toBeInTheDocument();
    });

    it('shares one catalog fetch with the rest of the page', async () => {
      spy.listResult = [aWatchZone({ workTagGroups: ['builders'] }), aSecondWatchZone({ workTagGroups: ['tree_surgeons'] })];

      renderWithRouter(
        <WatchZoneListPage repository={spy} workTagCatalog={workTagSpy} tier="Pro" />,
      );

      await screen.findByText('Types of work: Tree surgeons');
      expect(workTagSpy.fetchCatalogCalls).toBe(1);
    });
  });
});
