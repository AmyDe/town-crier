import React from 'react';
import { render, screen, act } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { WatchZoneEditPage } from '../WatchZoneEditPage';
import { SpyWorkTagCatalog } from './spies/spy-work-tag-catalog';
import { resetWorkTagCatalogCache } from '../useWorkTagCatalog';
import { SpyWatchZoneRepository } from './spies/spy-watch-zone-repository';
import {
  aLargeWatchZoneBoundary,
  aWatchZone,
  aWatchZoneBoundary,
  zonePreferences,
} from './fixtures/watch-zone.fixtures';
import { appStoreUrl } from '../../../config/links';

interface LatLngPayload {
  latlng: { lat: number; lng: number };
}

interface MockMarkerEventHandlers {
  click?: () => void;
}

interface MockMarkerProps {
  position: [number, number];
  eventHandlers?: MockMarkerEventHandlers;
}

interface PathLayerProps {
  positions: [number, number][];
}

const { capturedMapEvents } = vi.hoisted(() => ({
  capturedMapEvents: { click: undefined as ((event: LatLngPayload) => void) | undefined },
}));

vi.mock('react-leaflet', () => ({
  MapContainer: ({ children }: { children: React.ReactNode }) => (
    <div data-testid="map-container">{children}</div>
  ),
  TileLayer: () => <div data-testid="tile-layer" />,
  Marker: ({ position, eventHandlers }: MockMarkerProps) => (
    <div data-testid="map-marker" data-lat={position[0]} data-lng={position[1]}>
      {eventHandlers?.click && (
        <button type="button" data-testid="marker-click" onClick={eventHandlers.click}>
          marker
        </button>
      )}
    </div>
  ),
  Polygon: ({ positions }: PathLayerProps) => (
    <div data-testid="boundary-polygon" data-count={positions.length} />
  ),
  Polyline: ({ positions }: PathLayerProps) => (
    <div data-testid="boundary-polyline" data-count={positions.length} />
  ),
  useMapEvents: (handlers: { click?: (event: LatLngPayload) => void }) => {
    capturedMapEvents.click = handlers.click;
    return null;
  },
}));

function renderWithRouter(ui: React.ReactElement) {
  return render(<MemoryRouter>{ui}</MemoryRouter>);
}

describe('WatchZoneEditPage', () => {
  let spy: SpyWatchZoneRepository;
  let workTagSpy: SpyWorkTagCatalog;

  beforeEach(() => {
    resetWorkTagCatalogCache();
    workTagSpy = new SpyWorkTagCatalog();
    spy = new SpyWatchZoneRepository();
  });

  it('renders zone name and four notification preference checkboxes', async () => {
    spy.getPreferencesResult = zonePreferences({
      newApplicationPush: true,
      newApplicationEmail: true,
      decisionPush: false,
      decisionEmail: true,
    });

    renderWithRouter(
      <WatchZoneEditPage repository={spy} workTagCatalog={workTagSpy} zone={aWatchZone()} />,
    );

    const nameInput = screen.getByRole('textbox', { name: /zone name/i });
    expect(nameInput).toHaveValue('Home');

    const newAppPushCheckbox = await screen.findByRole('checkbox', {
      name: /new applications.*push/i,
    });
    expect(newAppPushCheckbox).toBeChecked();

    const newAppEmailCheckbox = screen.getByRole('checkbox', {
      name: /new applications.*email/i,
    });
    expect(newAppEmailCheckbox).toBeChecked();

    const decisionPushCheckbox = screen.getByRole('checkbox', {
      name: /decision.*push/i,
    });
    expect(decisionPushCheckbox).not.toBeChecked();

    const decisionEmailCheckbox = screen.getByRole('checkbox', {
      name: /decision.*email/i,
    });
    expect(decisionEmailCheckbox).toBeChecked();
  });

  it('saves updated preferences when a per-channel toggle is clicked', async () => {
    const user = userEvent.setup();
    spy.getPreferencesResult = zonePreferences({
      newApplicationPush: true,
      newApplicationEmail: true,
      decisionPush: false,
      decisionEmail: true,
    });

    renderWithRouter(
      <WatchZoneEditPage repository={spy} workTagCatalog={workTagSpy} zone={aWatchZone()} />,
    );

    const decisionPushCheckbox = await screen.findByRole('checkbox', {
      name: /decision.*push/i,
    });

    spy.getPreferencesResult = zonePreferences({
      newApplicationPush: true,
      newApplicationEmail: true,
      decisionPush: true,
      decisionEmail: true,
    });

    await user.click(decisionPushCheckbox);

    expect(spy.updatePreferencesCalls).toHaveLength(1);
    expect(spy.updatePreferencesCalls[0]?.data).toEqual({
      newApplicationPush: true,
      newApplicationEmail: true,
      decisionPush: true,
      decisionEmail: true,
    });
  });

  it('shows loading state while preferences load', () => {
    spy.getPreferences = () => new Promise(() => {});

    renderWithRouter(
      <WatchZoneEditPage repository={spy} workTagCatalog={workTagSpy} zone={aWatchZone()} />,
    );

    expect(screen.getByText(/loading/i)).toBeInTheDocument();
  });

  it('shows error when preferences fail to load', async () => {
    spy.getPreferencesError = new Error('Not found');

    renderWithRouter(
      <WatchZoneEditPage repository={spy} workTagCatalog={workTagSpy} zone={aWatchZone()} />,
    );

    expect(await screen.findByText('Not found')).toBeInTheDocument();
  });

  it('shows zone details (radius)', async () => {
    spy.getPreferencesResult = zonePreferences();

    renderWithRouter(
      <WatchZoneEditPage repository={spy} workTagCatalog={workTagSpy} zone={aWatchZone({ radiusMetres: 2000 })} />,
    );

    await screen.findByRole('checkbox', { name: /new applications.*push/i });
    const selectedRadio = screen.getByRole('radio', { name: '2 km' });
    expect(selectedRadio).toBeChecked();
  });

  it('has a back link to the list', () => {
    spy.getPreferencesResult = zonePreferences();

    renderWithRouter(
      <WatchZoneEditPage repository={spy} workTagCatalog={workTagSpy} zone={aWatchZone()} />,
    );

    const backLink = screen.getByRole('link', { name: /back to watch zones/i });
    expect(backLink).toHaveAttribute('href', '/watch-zones');
  });

  it('renders zone name in an editable text input', async () => {
    spy.getPreferencesResult = zonePreferences();

    renderWithRouter(
      <WatchZoneEditPage repository={spy} workTagCatalog={workTagSpy} zone={aWatchZone({ name: 'Home' })} />,
    );

    const nameInput = screen.getByRole('textbox', { name: /zone name/i });
    expect(nameInput).toHaveValue('Home');
  });

  it('renders radius as an editable radio group', async () => {
    spy.getPreferencesResult = zonePreferences();

    renderWithRouter(
      <WatchZoneEditPage repository={spy} workTagCatalog={workTagSpy} zone={aWatchZone({ radiusMetres: 2000 })} />,
    );

    const radiusGroup = screen.getByRole('radiogroup', { name: /radius/i });
    expect(radiusGroup).toBeInTheDocument();

    const selectedRadio = screen.getByRole('radio', { name: '2 km' });
    expect(selectedRadio).toBeChecked();
  });

  it('shows save button when name changes', async () => {
    const user = userEvent.setup();
    spy.getPreferencesResult = zonePreferences();

    renderWithRouter(
      <WatchZoneEditPage repository={spy} workTagCatalog={workTagSpy} zone={aWatchZone({ name: 'Home' })} />,
    );

    const nameInput = screen.getByRole('textbox', { name: /zone name/i });
    await user.clear(nameInput);
    await user.type(nameInput, 'Office');

    const saveButton = screen.getByRole('button', { name: /save/i });
    expect(saveButton).toBeInTheDocument();
    expect(saveButton).toBeEnabled();
  });

  it('hides save button when no changes are made', () => {
    spy.getPreferencesResult = zonePreferences();

    renderWithRouter(
      <WatchZoneEditPage repository={spy} workTagCatalog={workTagSpy} zone={aWatchZone()} />,
    );

    expect(screen.queryByRole('button', { name: /save/i })).not.toBeInTheDocument();
  });

  it('calls updateZone on save', async () => {
    const user = userEvent.setup();
    spy.getPreferencesResult = zonePreferences();
    spy.updateZoneResult = aWatchZone({ name: 'Office' });

    renderWithRouter(
      <WatchZoneEditPage repository={spy} workTagCatalog={workTagSpy} zone={aWatchZone({ name: 'Home' })} />,
    );

    const nameInput = screen.getByRole('textbox', { name: /zone name/i });
    await user.clear(nameInput);
    await user.type(nameInput, 'Office');

    const saveButton = screen.getByRole('button', { name: /save/i });
    await user.click(saveButton);

    expect(spy.updateZoneCalls).toHaveLength(1);
    expect(spy.updateZoneCalls[0]?.data).toEqual({ name: 'Office' });
  });

  it('shows validation error for empty zone name', async () => {
    const user = userEvent.setup();
    spy.getPreferencesResult = zonePreferences();

    renderWithRouter(
      <WatchZoneEditPage repository={spy} workTagCatalog={workTagSpy} zone={aWatchZone({ name: 'Home' })} />,
    );

    const nameInput = screen.getByRole('textbox', { name: /zone name/i });
    await user.clear(nameInput);

    expect(screen.getByText('Zone name is required')).toBeInTheDocument();
  });

  it('shows save button when radius changes', async () => {
    const user = userEvent.setup();
    spy.getPreferencesResult = zonePreferences();

    renderWithRouter(
      <WatchZoneEditPage repository={spy} workTagCatalog={workTagSpy} zone={aWatchZone({ radiusMetres: 2000 })} />,
    );

    const fiveKmRadio = screen.getByRole('radio', { name: '5 km' });
    await user.click(fiveKmRadio);

    const saveButton = screen.getByRole('button', { name: /save/i });
    expect(saveButton).toBeInTheDocument();
  });

  describe('large-zone warning', () => {
    const TITLE = 'Large zones can be slower to browse';

    it('hides the warning at exactly 2km', () => {
      spy.getPreferencesResult = zonePreferences();

      renderWithRouter(
        <WatchZoneEditPage repository={spy} workTagCatalog={workTagSpy} zone={aWatchZone({ radiusMetres: 2000 })} />,
      );

      expect(screen.queryByText(TITLE)).not.toBeInTheDocument();
    });

    it('shows the warning when the zone radius is above 2km', () => {
      spy.getPreferencesResult = zonePreferences();

      renderWithRouter(
        <WatchZoneEditPage repository={spy} workTagCatalog={workTagSpy} zone={aWatchZone({ radiusMetres: 5000 })} />,
      );

      expect(screen.getByText(TITLE)).toBeInTheDocument();
    });

    it('appears when the user picks a large radius and disappears when they pick a small one', async () => {
      const user = userEvent.setup();
      spy.getPreferencesResult = zonePreferences();

      renderWithRouter(
        <WatchZoneEditPage repository={spy} workTagCatalog={workTagSpy} zone={aWatchZone({ radiusMetres: 1000 })} />,
      );

      expect(screen.queryByText(TITLE)).not.toBeInTheDocument();

      await user.click(screen.getByRole('radio', { name: '5 km' }));
      expect(screen.getByText(TITLE)).toBeInTheDocument();

      await user.click(screen.getByRole('radio', { name: '1 km' }));
      expect(screen.queryByText(TITLE)).not.toBeInTheDocument();
    });

    it('uses the saved boundary, not the radius, for a custom-shape zone', () => {
      spy.getPreferencesResult = zonePreferences();

      const { unmount } = renderWithRouter(
        <WatchZoneEditPage
          repository={spy} workTagCatalog={workTagSpy}
          zone={aWatchZone({ radiusMetres: 10000, boundary: aWatchZoneBoundary() })}
          tier="Personal"
        />,
      );
      expect(screen.queryByText(TITLE)).not.toBeInTheDocument();
      unmount();

      renderWithRouter(
        <WatchZoneEditPage
          repository={spy} workTagCatalog={workTagSpy}
          zone={aWatchZone({ radiusMetres: 500, boundary: aLargeWatchZoneBoundary() })}
          tier="Personal"
        />,
      );
      expect(screen.getByText(TITLE)).toBeInTheDocument();
    });

    it('follows the radius again after switching a custom zone back to circle', async () => {
      const user = userEvent.setup();
      spy.getPreferencesResult = zonePreferences();

      renderWithRouter(
        <WatchZoneEditPage
          repository={spy} workTagCatalog={workTagSpy}
          zone={aWatchZone({ radiusMetres: 500, boundary: aLargeWatchZoneBoundary() })}
          tier="Personal"
        />,
      );
      expect(screen.getByText(TITLE)).toBeInTheDocument();

      await user.click(screen.getByRole('radio', { name: /^circle$/i }));

      expect(screen.queryByText(TITLE)).not.toBeInTheDocument();
    });

    it('updates live while a custom shape is being drawn, before the ring is closed', async () => {
      const user = userEvent.setup();
      spy.getPreferencesResult = zonePreferences();

      renderWithRouter(
        <WatchZoneEditPage
          repository={spy} workTagCatalog={workTagSpy}
          zone={aWatchZone({ radiusMetres: 5000, boundary: null })}
          tier="Personal"
        />,
      );
      expect(screen.getByText(TITLE)).toBeInTheDocument();

      await user.click(screen.getByRole('radio', { name: /^custom shape$/i }));
      expect(screen.queryByText(TITLE)).not.toBeInTheDocument();

      act(() => {
        capturedMapEvents.click?.({ latlng: { lat: 51.95, lng: -1.05 } });
      });
      act(() => {
        capturedMapEvents.click?.({ latlng: { lat: 51.95, lng: -0.95 } });
      });
      act(() => {
        capturedMapEvents.click?.({ latlng: { lat: 52.05, lng: -0.95 } });
      });

      expect(screen.getByText(TITLE)).toBeInTheDocument();
    });
  });

  describe('per-zone notification toggles', () => {
    it('renders push and instant-email toggles for Pro tier reflecting zone state', async () => {
      spy.getPreferencesResult = zonePreferences();

      renderWithRouter(
        <WatchZoneEditPage
          repository={spy} workTagCatalog={workTagSpy}
          zone={aWatchZone({ pushEnabled: true, emailInstantEnabled: false })}
          tier="Pro"
        />,
      );

      const pushSwitch = await screen.findByRole('switch', { name: /push notifications/i });
      const emailSwitch = screen.getByRole('switch', { name: /instant emails/i });

      expect(pushSwitch).toHaveAttribute('aria-checked', 'true');
      expect(emailSwitch).toHaveAttribute('aria-checked', 'false');
    });

    it('renders push and instant-email toggles for Personal tier', async () => {
      spy.getPreferencesResult = zonePreferences();

      renderWithRouter(
        <WatchZoneEditPage
          repository={spy} workTagCatalog={workTagSpy}
          zone={aWatchZone({ pushEnabled: true, emailInstantEnabled: true })}
          tier="Personal"
        />,
      );

      expect(
        await screen.findByRole('switch', { name: /push notifications/i }),
      ).toBeInTheDocument();
      expect(screen.getByRole('switch', { name: /instant emails/i })).toBeInTheDocument();
    });

    it('hides push and instant-email toggles for Free tier', () => {
      spy.getPreferencesResult = zonePreferences();

      renderWithRouter(
        <WatchZoneEditPage repository={spy} workTagCatalog={workTagSpy} zone={aWatchZone()} tier="Free" />,
      );

      expect(
        screen.queryByRole('switch', { name: /push notifications/i }),
      ).not.toBeInTheDocument();
      expect(
        screen.queryByRole('switch', { name: /instant emails/i }),
      ).not.toBeInTheDocument();
    });

    it('toggling push enables the save button and patches the flag on save', async () => {
      const user = userEvent.setup();
      spy.getPreferencesResult = zonePreferences();
      spy.updateZoneResult = aWatchZone({ pushEnabled: false, emailInstantEnabled: true });

      renderWithRouter(
        <WatchZoneEditPage
          repository={spy} workTagCatalog={workTagSpy}
          zone={aWatchZone({ pushEnabled: true, emailInstantEnabled: true })}
          tier="Pro"
        />,
      );

      const pushSwitch = await screen.findByRole('switch', { name: /push notifications/i });
      await user.click(pushSwitch);

      const saveButton = screen.getByRole('button', { name: /save/i });
      expect(saveButton).toBeEnabled();

      await user.click(saveButton);

      expect(spy.updateZoneCalls).toHaveLength(1);
      expect(spy.updateZoneCalls[0]?.data).toEqual({ pushEnabled: false });
    });

    it('toggling instant-email enables the save button and patches the flag on save', async () => {
      const user = userEvent.setup();
      spy.getPreferencesResult = zonePreferences();
      spy.updateZoneResult = aWatchZone({ pushEnabled: true, emailInstantEnabled: false });

      renderWithRouter(
        <WatchZoneEditPage
          repository={spy} workTagCatalog={workTagSpy}
          zone={aWatchZone({ pushEnabled: true, emailInstantEnabled: true })}
          tier="Pro"
        />,
      );

      const emailSwitch = await screen.findByRole('switch', { name: /instant emails/i });
      await user.click(emailSwitch);

      const saveButton = screen.getByRole('button', { name: /save/i });
      await user.click(saveButton);

      expect(spy.updateZoneCalls).toHaveLength(1);
      expect(spy.updateZoneCalls[0]?.data).toEqual({ emailInstantEnabled: false });
    });
  });

  describe('shape mode', () => {
    it('shows RadiusPicker and the custom-shape upsell, with no shape toggle, for Free tier', () => {
      spy.getPreferencesResult = zonePreferences();

      renderWithRouter(
        <WatchZoneEditPage repository={spy} workTagCatalog={workTagSpy} zone={aWatchZone()} tier="Free" />,
      );

      expect(screen.getByRole('radiogroup', { name: /radius/i })).toBeInTheDocument();
      expect(screen.queryByRole('radiogroup', { name: /shape/i })).not.toBeInTheDocument();
      expect(screen.getByRole('heading', { name: /draw any shape/i })).toBeInTheDocument();

      const cta = screen.getByRole('link', { name: /upgrade/i });
      expect(cta).toHaveAttribute(
        'href',
        appStoreUrl('web-watch-zone-edit-custom-shape'),
      );
      expect(cta).toHaveAttribute('target', '_blank');
      expect(cta).toHaveAttribute('rel', 'noopener noreferrer');
    });

    it('surfaces a locked notice and the custom-shape upsell, not the radius picker, for a Free-tier user holding a pre-existing custom-shape zone', () => {
      spy.getPreferencesResult = zonePreferences();
      const boundary = aWatchZoneBoundary();

      renderWithRouter(
        <WatchZoneEditPage repository={spy} workTagCatalog={workTagSpy} zone={aWatchZone({ boundary })} tier="Free" />,
      );

      expect(screen.getByText(/this zone uses a custom shape/i)).toBeInTheDocument();
      expect(screen.queryByRole('radiogroup', { name: /radius/i })).not.toBeInTheDocument();
      expect(screen.getByRole('heading', { name: /draw any shape/i })).toBeInTheDocument();
      expect(screen.queryByTestId('boundary-polygon')).not.toBeInTheDocument();
    });

    it('shows the shape toggle in circle mode for a paid tier with a plain circle zone', () => {
      spy.getPreferencesResult = zonePreferences();

      renderWithRouter(
        <WatchZoneEditPage repository={spy} workTagCatalog={workTagSpy} zone={aWatchZone({ boundary: null })} tier="Pro" />,
      );

      const toggle = screen.getByRole('radiogroup', { name: /shape/i });
      expect(toggle).toBeInTheDocument();
      expect(screen.getByRole('radio', { name: /^circle$/i })).toBeChecked();
      expect(screen.getByRole('radiogroup', { name: /radius/i })).toBeInTheDocument();
      expect(
        screen.queryByRole('heading', { name: /draw any shape/i }),
      ).not.toBeInTheDocument();
    });

    it('initialises custom mode and renders the existing boundary for a custom-shape zone', () => {
      spy.getPreferencesResult = zonePreferences();
      const boundary = aWatchZoneBoundary();

      renderWithRouter(
        <WatchZoneEditPage repository={spy} workTagCatalog={workTagSpy} zone={aWatchZone({ boundary })} tier="Personal" />,
      );

      expect(screen.getByRole('radio', { name: /^custom shape$/i })).toBeChecked();
      expect(screen.queryByRole('radiogroup', { name: /radius/i })).not.toBeInTheDocument();
      expect(screen.getByTestId('boundary-polygon')).toBeInTheDocument();
      expect(screen.getAllByTestId('map-marker')).toHaveLength(4);
    });

    it('sends an explicit null boundary when switching a custom zone back to circle', async () => {
      const user = userEvent.setup();
      spy.getPreferencesResult = zonePreferences();
      const boundary = aWatchZoneBoundary();
      spy.updateZoneResult = aWatchZone({ boundary: null });

      renderWithRouter(
        <WatchZoneEditPage repository={spy} workTagCatalog={workTagSpy} zone={aWatchZone({ boundary })} tier="Personal" />,
      );

      await user.click(screen.getByRole('radio', { name: /^circle$/i }));

      const saveButton = screen.getByRole('button', { name: /save/i });
      await user.click(saveButton);

      expect(spy.updateZoneCalls).toHaveLength(1);
      expect(spy.updateZoneCalls[0]?.data).toEqual({ boundary: null });
    });

    it('draws a polygon and saves the zone with the new boundary', async () => {
      const user = userEvent.setup();
      spy.getPreferencesResult = zonePreferences();
      spy.updateZoneResult = aWatchZone({ boundary: aWatchZoneBoundary() });

      renderWithRouter(
        <WatchZoneEditPage
          repository={spy} workTagCatalog={workTagSpy}
          zone={aWatchZone({ boundary: null })}
          tier="Personal"
        />,
      );

      await user.click(screen.getByRole('radio', { name: /^custom shape$/i }));

      act(() => {
        capturedMapEvents.click?.({ latlng: { lat: 52.2, lng: 0.1 } });
      });
      act(() => {
        capturedMapEvents.click?.({ latlng: { lat: 52.2, lng: 0.12 } });
      });
      act(() => {
        capturedMapEvents.click?.({ latlng: { lat: 52.21, lng: 0.12 } });
      });

      const closeButton = screen.getAllByTestId('marker-click')[0];
      await user.click(closeButton!);

      const saveButton = screen.getByRole('button', { name: /save/i });
      await user.click(saveButton);

      expect(spy.updateZoneCalls).toHaveLength(1);
      expect(spy.updateZoneCalls[0]?.data).toEqual({
        boundary: {
          type: 'Polygon',
          coordinates: [
            [
              [0.1, 52.2],
              [0.12, 52.2],
              [0.12, 52.21],
              [0.1, 52.2],
            ],
          ],
        },
      });
    });
  });
  describe('work types', () => {
    function renderEdit(zone = aWatchZone(), tier?: 'Free' | 'Personal' | 'Pro') {
      spy.getPreferencesResult = zonePreferences();
      return renderWithRouter(
        <WatchZoneEditPage
          repository={spy}
          workTagCatalog={workTagSpy}
          zone={zone}
          tier={tier}
        />,
      );
    }

    it('shows Pro the row with the stored summary and opens the dialog', async () => {
      const user = userEvent.setup();
      renderEdit(aWatchZone({ workTagGroups: ['builders'] }), 'Pro');

      const row = await screen.findByRole('button', { name: /trade filters.*builders/i });
      await user.click(row);

      expect(screen.getByRole('dialog', { name: 'Trade filters' })).toBeInTheDocument();
    });

    it('shows locked tags in Advanced as disabled and checked with From text', async () => {
      const user = userEvent.setup();
      renderEdit(aWatchZone({ workTagGroups: ['builders'] }), 'Pro');

      await user.click(await screen.findByRole('button', { name: /trade filters/i }));
      await user.click(screen.getByRole('tab', { name: 'Advanced' }));

      const locked = screen.getByRole('checkbox', { name: 'Rear extensions' });
      expect(locked).toBeDisabled();
      expect(locked).toBeChecked();
      expect(locked).toHaveAccessibleDescription('From Builders');
    });

    it('saves a picked group as a PATCH with both work keys', async () => {
      const user = userEvent.setup();
      spy.updateZoneResult = aWatchZone({ workTagGroups: ['tree_surgeons'] });
      renderEdit(aWatchZone(), 'Pro');

      await user.click(await screen.findByRole('button', { name: /trade filters/i }));
      await user.click(screen.getByRole('checkbox', { name: 'Tree surgeons' }));
      await user.click(screen.getByRole('button', { name: 'Done' }));
      await user.click(screen.getByRole('button', { name: /save zone changes/i }));

      expect(spy.updateZoneCalls[0]?.data).toEqual({
        workTags: [],
        workTagGroups: ['tree_surgeons'],
      });
    });

    it.each(['Free', 'Personal'] as const)(
      'shows %s the locked link and upsell footer when no filter is stored',
      async (tier) => {
        renderEdit(aWatchZone(), tier);

        const link = await screen.findByRole('link', { name: /trade filters/i });
        expect(link).toHaveAttribute('href', appStoreUrl('web-watch-zone-work-tags'));
        expect(screen.getByText(/part of pro\./i)).toBeInTheDocument();
      },
    );

    it('shows a downgraded user the summary and the switched-off footer, and a rename omits work keys', async () => {
      const user = userEvent.setup();
      spy.updateZoneResult = aWatchZone({ name: 'Renamed', workTagGroups: ['builders'] });
      renderEdit(aWatchZone({ workTagGroups: ['builders'] }), 'Personal');

      expect(await screen.findByRole('link', { name: /trade filters.*builders/i })).toBeInTheDocument();
      expect(screen.getByText(/saved but switched off/i)).toBeInTheDocument();

      const nameInput = screen.getByRole('textbox', { name: /zone name/i });
      await user.clear(nameInput);
      await user.type(nameInput, 'Renamed');
      await user.click(screen.getByRole('button', { name: /save zone changes/i }));

      expect(spy.updateZoneCalls[0]?.data).toEqual({ name: 'Renamed' });
    });
  });
});
