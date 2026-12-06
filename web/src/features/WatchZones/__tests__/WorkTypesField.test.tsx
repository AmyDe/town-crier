import { fireEvent, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, it, expect } from 'vitest';
import { useState } from 'react';
import { WorkTypesField } from '../WorkTypesField';
import type { WorkSelection } from '../workTagSelection';
import type { SubscriptionTier, WorkTagCatalog } from '../../../domain/types';
import { aWorkTagCatalog } from './fixtures/work-tag.fixtures';
import { appStoreUrl } from '../../../config/links';

interface HarnessProps {
  tier: SubscriptionTier;
  initial?: WorkSelection;
  status?: 'loading' | 'loaded' | 'failed';
  catalog?: WorkTagCatalog | null;
  retry?: () => Promise<WorkTagCatalog | null>;
  onChangeSpy?: (s: WorkSelection) => void;
}

function Harness({ tier, initial, status = 'loaded', catalog, retry, onChangeSpy }: HarnessProps) {
  const [selection, setSelection] = useState<WorkSelection>(initial ?? { tags: [], groups: [] });
  const [live, setLive] = useState<{ status: HarnessProps['status']; catalog: WorkTagCatalog | null }>({
    status,
    catalog: catalog === undefined ? (status === 'loaded' ? aWorkTagCatalog() : null) : catalog,
  });
  return (
    <WorkTypesField
      tier={tier}
      selection={selection}
      catalogStatus={live.status ?? 'loaded'}
      catalog={live.catalog}
      retry={async () => {
        const loaded = await (retry ?? (async () => null))();
        setLive(loaded ? { status: 'loaded', catalog: loaded } : { status: 'failed', catalog: null });
        return loaded;
      }}
      onChange={(s) => {
        setSelection(s);
        onChangeSpy?.(s);
      }}
    />
  );
}

describe('WorkTypesField', () => {
  describe('Pro', () => {
    it('shows All as the value of an empty selection, with no footer', () => {
      render(<Harness tier="Pro" />);

      expect(screen.getByRole('heading', { name: 'Types of work' })).toBeInTheDocument();
      const row = screen.getByRole('button', { name: /types of work/i });
      expect(row).toHaveTextContent('All');
      expect(screen.queryByText(/part of pro/i)).not.toBeInTheDocument();
    });

    it('shows the summary of the stored selection', () => {
      render(<Harness tier="Pro" initial={{ tags: [], groups: ['builders', 'tree_surgeons'] }} />);

      expect(screen.getByRole('button', { name: /types of work/i })).toHaveTextContent(
        'Builders, Tree surgeons',
      );
    });

    it('shows Loading while the catalog loads and does not open a dialog', async () => {
      render(<Harness tier="Pro" status="loading" />);

      const row = screen.getByRole('button', { name: /types of work/i });
      expect(row).toHaveTextContent('Loading');
      await userEvent.click(row);

      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });

    it('shows Unavailable on failure, and a tap retries then opens the picker', async () => {
      const retries: number[] = [];
      render(
        <Harness
          tier="Pro"
          status="failed"
          retry={async () => {
            retries.push(1);
            return aWorkTagCatalog();
          }}
        />,
      );
      const row = screen.getByRole('button', { name: /types of work/i });
      expect(row).toHaveTextContent('Unavailable');

      await userEvent.click(row);

      expect(retries).toHaveLength(1);
      expect(await screen.findByRole('dialog', { name: 'Types of work' })).toBeInTheDocument();
    });

    it('does not open the picker when the retry fails', async () => {
      render(<Harness tier="Pro" status="failed" retry={async () => null} />);

      await userEvent.click(screen.getByRole('button', { name: /types of work/i }));

      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });

    it('opens the picker dialog on Simple with the intro, footer and group rows', async () => {
      render(<Harness tier="Pro" />);

      await userEvent.click(screen.getByRole('button', { name: /types of work/i }));

      const dialog = screen.getByRole('dialog', { name: 'Types of work' });
      expect(
        within(dialog).getByText(
          'Get alerts only for applications that match. Nothing picked means every application in this zone.',
        ),
      ).toBeInTheDocument();
      expect(
        within(dialog).getByText(
          "This applies to push alerts, emails and webhooks. Types of work are added automatically and can be wrong. If we can't tell the type of work, you still get the alert.",
        ),
      ).toBeInTheDocument();
      expect(within(dialog).getByRole('tab', { name: 'Simple' })).toHaveAttribute(
        'aria-selected',
        'true',
      );
      expect(within(dialog).getByRole('tab', { name: 'Advanced' })).toHaveAttribute(
        'aria-selected',
        'false',
      );
      expect(within(dialog).getByRole('tablist')).toBeInTheDocument();
      expect(within(dialog).getByRole('checkbox', { name: 'Builders' })).not.toBeChecked();
      expect(within(dialog).getByRole('checkbox', { name: 'Builders' })).toHaveAccessibleDescription(
        'Rear extensions, Loft conversions',
      );
    });

    it('moves focus to the selected tab on open so the top of the dialog is in view', async () => {
      render(<Harness tier="Pro" />);

      await userEvent.click(screen.getByRole('button', { name: /types of work/i }));

      expect(screen.getByRole('tab', { name: 'Simple' })).toHaveFocus();
    });

    it('focuses the Advanced tab on open when the zone has uncovered tags', async () => {
      render(<Harness tier="Pro" initial={{ tags: ['tree_work'], groups: [] }} />);

      await userEvent.click(screen.getByRole('button', { name: /types of work/i }));

      expect(screen.getByRole('tab', { name: 'Advanced' })).toHaveFocus();
    });

    it('ticking a group updates the selection and the row summary after Done', async () => {
      render(<Harness tier="Pro" />);
      const row = screen.getByRole('button', { name: /types of work/i });
      await userEvent.click(row);

      await userEvent.click(screen.getByRole('checkbox', { name: 'Builders' }));
      await userEvent.click(screen.getByRole('button', { name: 'Done' }));

      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
      expect(screen.getByRole('button', { name: /types of work/i })).toHaveTextContent('Builders');
      expect(screen.getByRole('button', { name: /types of work/i })).toHaveFocus();
    });

    it('Escape closes the dialog and keeps the selection', async () => {
      render(<Harness tier="Pro" />);
      await userEvent.click(screen.getByRole('button', { name: /types of work/i }));
      await userEvent.click(screen.getByRole('checkbox', { name: 'Tree surgeons' }));

      fireEvent(screen.getByRole('dialog'), new Event('cancel', { cancelable: true }));

      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
      expect(screen.getByRole('button', { name: /types of work/i })).toHaveTextContent(
        'Tree surgeons',
      );
    });

    it('shows locked tags in Advanced as disabled and checked with a From description', async () => {
      render(<Harness tier="Pro" initial={{ tags: [], groups: ['builders', 'solar_installers'] }} />);
      await userEvent.click(screen.getByRole('button', { name: /types of work/i }));

      await userEvent.click(screen.getByRole('tab', { name: 'Advanced' }));

      const locked = screen.getByRole('checkbox', { name: 'Loft conversions' });
      expect(locked).toBeDisabled();
      expect(locked).toBeChecked();
      expect(locked).toHaveAccessibleDescription('From Builders, Solar installers');
      const free = screen.getByRole('checkbox', { name: 'New dwellings' });
      expect(free).toBeEnabled();
      expect(free).not.toBeChecked();
    });

    it('ticking an advanced tag adds it to the selection', async () => {
      const changes: WorkSelection[] = [];
      render(<Harness tier="Pro" onChangeSpy={(s) => changes.push(s)} />);
      await userEvent.click(screen.getByRole('button', { name: /types of work/i }));
      await userEvent.click(screen.getByRole('tab', { name: 'Advanced' }));

      await userEvent.click(screen.getByRole('checkbox', { name: 'Tree work' }));

      expect(changes.at(-1)).toEqual({ tags: ['tree_work'], groups: [] });
    });

    it('opens on Advanced when a tag is not covered by a selected group, and notes it in Simple', async () => {
      render(<Harness tier="Pro" initial={{ tags: ['tree_work'], groups: [] }} />);
      await userEvent.click(screen.getByRole('button', { name: /types of work/i }));
      expect(screen.getByRole('tab', { name: 'Advanced' })).toHaveAttribute('aria-selected', 'true');

      await userEvent.click(screen.getByRole('tab', { name: 'Simple' }));

      expect(
        screen.getByText('Plus 1 specific types of work. Switch to Advanced to change them.'),
      ).toBeInTheDocument();
    });

    it('Clear all is disabled when nothing is selected and empties both lists otherwise', async () => {
      const changes: WorkSelection[] = [];
      render(
        <Harness
          tier="Pro"
          initial={{ tags: ['tree_work'], groups: ['builders'] }}
          onChangeSpy={(s) => changes.push(s)}
        />,
      );
      await userEvent.click(screen.getByRole('button', { name: /types of work/i }));

      await userEvent.click(screen.getByRole('button', { name: 'Clear all' }));

      expect(changes.at(-1)).toEqual({ tags: [], groups: [] });
      expect(screen.getByRole('button', { name: 'Clear all' })).toBeDisabled();
    });
  });

  describe('non-Pro', () => {
    it.each<SubscriptionTier>(['Free', 'Personal'])(
      '%s without a stored filter sees a locked link to the App Store and the upsell footer',
      (tier) => {
        render(<Harness tier={tier} />);

        const link = screen.getByRole('link', { name: /types of work/i });
        expect(link).toHaveAttribute('href', appStoreUrl('web-watch-zone-work-tags'));
        expect(link).toHaveTextContent('Pro');
        expect(
          screen.getByText(
            'Only get alerts for the work you do, such as extensions or solar panels. Part of Pro.',
          ),
        ).toBeInTheDocument();
        expect(screen.queryByRole('button', { name: /types of work/i })).not.toBeInTheDocument();
      },
    );

    it('with a stored filter shows the summary and the switched-off footer', () => {
      render(<Harness tier="Personal" initial={{ tags: [], groups: ['builders'] }} />);

      expect(screen.getByRole('link', { name: /types of work/i })).toHaveTextContent('Builders');
      expect(
        screen.getByText(
          'Your types of work are saved but switched off. Upgrade to Pro to use them again.',
        ),
      ).toBeInTheDocument();
    });
  });
});
