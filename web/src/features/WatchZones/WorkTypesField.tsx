import { useState } from 'react';
import type { SubscriptionTier, WorkTagCatalog } from '../../domain/types';
import { workFilterSummary } from '../../domain/workTagCatalog';
import { appStoreUrl } from '../../config/links';
import type { WorkTagCatalogHandle } from './useWorkTagCatalog';
import { WorkTagPickerDialog } from './WorkTagPickerDialog';
import type { WorkSelection } from './workTagSelection';
import styles from './WorkTypesField.module.css';

interface Props {
  tier: SubscriptionTier;
  selection: WorkSelection;
  catalogStatus: WorkTagCatalogHandle['status'];
  catalog: WorkTagCatalog | null;
  retry: WorkTagCatalogHandle['retry'];
  onChange: (selection: WorkSelection) => void;
}

const UPSELL_FOOTER =
  'Find leads without the flood. Pick your trade, such as extensions or solar panels, and only get alerts for applications that could be a lead. Pick nothing and you get everything. Part of Pro.';
const SWITCHED_OFF_FOOTER =
  'Your trade filters are saved but switched off. Upgrade to Pro to use them again.';

function Chevron() {
  return (
    <svg className={styles.icon} width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M6 3.5L10.5 8L6 12.5" />
    </svg>
  );
}

function Lock() {
  return (
    <svg className={styles.icon} width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <rect x="3.5" y="7" width="9" height="6.5" rx="1.5" />
      <path d="M5.5 7V5a2.5 2.5 0 015 0v2" />
    </svg>
  );
}

export function WorkTypesField({ tier, selection, catalogStatus, catalog, retry, onChange }: Props) {
  const [pickerOpen, setPickerOpen] = useState(false);
  const hasStoredFilter = selection.tags.length > 0 || selection.groups.length > 0;
  const summary = workFilterSummary(selection.tags, selection.groups, catalog);

  if (tier !== 'Pro') {
    return (
      <section className={styles.section} aria-labelledby="work-types-heading">
        <h2 id="work-types-heading" className={styles.heading}>
          Trade filters
        </h2>
        <a
          className={styles.row}
          href={appStoreUrl('web-watch-zone-work-tags')}
          target="_blank"
          rel="noopener noreferrer"
        >
          <span className={styles.rowLabel}>Trade filters</span>
          <span className={styles.rowValue}>{hasStoredFilter ? summary : 'Pro'}</span>
          <Lock />
        </a>
        <p className={styles.footer}>{hasStoredFilter ? SWITCHED_OFF_FOOTER : UPSELL_FOOTER}</p>
      </section>
    );
  }

  const value =
    catalogStatus === 'loading' ? 'Loading' : catalogStatus === 'failed' ? 'Unavailable' : summary;

  async function handleClick() {
    if (catalogStatus === 'loading') return;
    if (catalogStatus === 'failed') {
      const loaded = await retry();
      if (loaded) setPickerOpen(true);
      return;
    }
    setPickerOpen(true);
  }

  return (
    <section className={styles.section} aria-labelledby="work-types-heading">
      <h2 id="work-types-heading" className={styles.heading}>
        Trade filters
      </h2>
      <button type="button" className={styles.row} onClick={handleClick} aria-haspopup="dialog">
        <span className={styles.rowLabel}>Trade filters</span>
        <span className={styles.rowValue}>{value}</span>
        <Chevron />
      </button>
      {pickerOpen && catalog && (
        <WorkTagPickerDialog
          catalog={catalog}
          selection={selection}
          onChange={onChange}
          onClose={() => setPickerOpen(false)}
        />
      )}
    </section>
  );
}
