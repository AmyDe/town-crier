import { useEffect, useId, useRef, useState } from 'react';
import type { WorkTagCatalog } from '../../domain/types';
import {
  clearSelection,
  hasUncoveredTags,
  initialMode,
  isLocked,
  lockingGroupLabels,
  toggleGroup,
  toggleTag,
  uncoveredTagCount,
  type PickerMode,
  type WorkSelection,
} from './workTagSelection';
import styles from './WorkTagPickerDialog.module.css';

interface Props {
  catalog: WorkTagCatalog;
  selection: WorkSelection;
  onChange: (selection: WorkSelection) => void;
  onClose: () => void;
}

const MODES: ReadonlyArray<{ mode: PickerMode; label: string }> = [
  { mode: 'simple', label: 'Simple' },
  { mode: 'advanced', label: 'Advanced' },
];

/** Modal picker for a zone's work types. Mount it to open it; it edits only the passed selection. */
export function WorkTagPickerDialog({ catalog, selection, onChange, onClose }: Props) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const selectedTabRef = useRef<HTMLButtonElement>(null);
  const idPrefix = useId();
  const [mode, setMode] = useState<PickerMode>(() => initialMode(selection, catalog));

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    const previouslyFocused = document.activeElement;
    dialog.showModal();
    selectedTabRef.current?.focus();
    return () => {
      dialog.close();
      if (previouslyFocused instanceof HTMLElement) {
        previouslyFocused.focus();
      }
    };
  }, []);

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    // Escape fires `cancel`; the parent owns visibility, so block the native close.
    function handleCancel(event: Event) {
      event.preventDefault();
      onClose();
    }
    dialog.addEventListener('cancel', handleCancel);
    return () => dialog.removeEventListener('cancel', handleCancel);
  }, [onClose]);

  const tagLabels = new Map(catalog.tags.map((t) => [t.key, t.label]));
  const hasSelection = selection.tags.length > 0 || selection.groups.length > 0;
  const uncovered = uncoveredTagCount(selection, catalog);

  return (
    <dialog ref={dialogRef} className={styles.dialog} aria-modal="true" aria-label="Types of work">
      <div className={styles.header}>
        <h2 className={styles.title}>Types of work</h2>
        <button
          type="button"
          className={styles.clearButton}
          onClick={() => onChange(clearSelection())}
          disabled={!hasSelection}
        >
          Clear all
        </button>
      </div>

      <p className={styles.intro}>
        Get alerts only for applications that match. Nothing picked means every application in
        this zone.
      </p>

      <div className={styles.tabs} role="tablist" aria-label="Picker mode">
        {MODES.map((option) => (
          <button
            key={option.mode}
            type="button"
            ref={mode === option.mode ? selectedTabRef : undefined}
            role="tab"
            id={`${idPrefix}-tab-${option.mode}`}
            aria-selected={mode === option.mode}
            aria-controls={`${idPrefix}-panel`}
            className={styles.tab}
            onClick={() => setMode(option.mode)}
          >
            {option.label}
          </button>
        ))}
      </div>

      <div
        className={styles.panel}
        role="tabpanel"
        id={`${idPrefix}-panel`}
        aria-labelledby={`${idPrefix}-tab-${mode}`}
      >
        {mode === 'simple' ? (
          <>
            <ul className={styles.list}>
              {catalog.groups.map((group) => {
                const labelId = `${idPrefix}-group-${group.key}`;
                const detailId = `${labelId}-detail`;
                const members = group.tags
                  .map((key) => tagLabels.get(key))
                  .filter((label): label is string => label !== undefined)
                  .join(', ');
                return (
                  <li key={group.key}>
                    <label className={styles.row}>
                      <input
                        type="checkbox"
                        className={styles.checkbox}
                        checked={selection.groups.includes(group.key)}
                        onChange={() => onChange(toggleGroup(selection, group.key))}
                        aria-labelledby={labelId}
                        aria-describedby={detailId}
                      />
                      <span className={styles.rowText}>
                        <span id={labelId} className={styles.rowLabel}>
                          {group.label}
                        </span>
                        <span id={detailId} className={styles.rowDetail}>
                          {members}
                        </span>
                      </span>
                    </label>
                  </li>
                );
              })}
            </ul>
            {hasUncoveredTags(selection, catalog) && (
              <p className={styles.note}>
                Plus {uncovered} specific types of work. Switch to Advanced to change them.
              </p>
            )}
          </>
        ) : (
          <ul className={styles.list}>
            {catalog.tags.map((tag) => {
              const locked = isLocked(selection, tag.key, catalog);
              const labelId = `${idPrefix}-tag-${tag.key}`;
              const detailId = `${labelId}-detail`;
              return (
                <li key={tag.key}>
                  <label className={locked ? `${styles.row} ${styles.rowLocked}` : styles.row}>
                    <input
                      type="checkbox"
                      className={styles.checkbox}
                      checked={locked || selection.tags.includes(tag.key)}
                      disabled={locked}
                      onChange={() => onChange(toggleTag(selection, tag.key, catalog))}
                      aria-labelledby={labelId}
                      aria-describedby={locked ? detailId : undefined}
                    />
                    <span className={styles.rowText}>
                      <span id={labelId} className={styles.rowLabel}>
                        {tag.label}
                      </span>
                      {locked && (
                        <span id={detailId} className={styles.rowDetail}>
                          From {lockingGroupLabels(selection, tag.key, catalog).join(', ')}
                        </span>
                      )}
                    </span>
                  </label>
                </li>
              );
            })}
          </ul>
        )}
      </div>

      <p className={styles.footer}>
        This applies to push alerts, emails and webhooks. Types of work are added automatically
        and can be wrong. If we can&apos;t tell the type of work, you still get the alert.
      </p>

      <div className={styles.actions}>
        <button type="button" className={styles.doneButton} onClick={onClose}>
          Done
        </button>
      </div>
    </dialog>
  );
}
