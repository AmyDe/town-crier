import { Link } from 'react-router';
import type { WatchZoneSummary, SubscriptionTier } from '../../domain/types';
import type { WatchZoneRepository } from '../../domain/ports/watch-zone-repository';
import type { WorkTagCatalogPort } from '../../domain/ports/work-tag-catalog-port';
import { useWorkTagCatalog } from './useWorkTagCatalog';
import { WorkTypesField } from './WorkTypesField';
import { useZonePreferences } from './useZonePreferences';
import { useZoneEdit } from './useZoneEdit';
import { useBoundaryDrawing } from '../../hooks/useBoundaryDrawing';
import { RadiusPicker } from '../../components/RadiusPicker/RadiusPicker';
import { LargeZoneWarning } from '../../components/LargeZoneWarning/LargeZoneWarning';
import { isLargeCircle, isLargeVertices } from '../../domain/largeZone';
import { Toggle } from '../../components/Toggle/Toggle';
import { ShapeModeToggle } from './ShapeModeToggle';
import { BoundaryMap } from '../../components/BoundaryMap/BoundaryMap';
import { CustomShapeUpsell } from '../../components/CustomShapeUpsell/CustomShapeUpsell';
import { appStoreUrl } from '../../config/links';
import styles from './WatchZoneEditPage.module.css';

interface Props {
  repository: WatchZoneRepository;
  workTagCatalog: WorkTagCatalogPort;
  zone: WatchZoneSummary;
  /** Per-zone push and instant-email toggles render only for Personal/Pro. Defaults to Free. */
  tier?: SubscriptionTier;
}

export function WatchZoneEditPage({ repository, workTagCatalog, zone, tier = 'Free' }: Props) {
  const { preferences, isLoading, error, updatePreferences } = useZonePreferences(
    repository,
    zone.id,
  );

  const drawing = useBoundaryDrawing(zone.boundary);
  const workTags = useWorkTagCatalog(workTagCatalog);
  const zoneEdit = useZoneEdit(repository, zone, drawing.boundary, {
    catalog: workTags.catalog,
    reloadCatalog: workTags.reload,
  });
  const showZoneNotificationToggles = tier !== 'Free';
  const canDrawCustomShape = tier !== 'Free';
  // A zone drawn while paid keeps its custom shape after a downgrade (paused, never converted).
  const zoneHasCustomShape = zoneEdit.shapeMode === 'custom';
  const isCustomShape = canDrawCustomShape && zoneHasCustomShape;
  // The radius picker would misrepresent a downgraded user's custom-shape zone, so it gets a locked notice instead.
  const shapeLockedByTier = zoneHasCustomShape && !canDrawCustomShape;
  const isLarge = zoneHasCustomShape
    ? isLargeVertices(drawing.vertices)
    : isLargeCircle(zoneEdit.radiusMetres);

  type PreferenceField =
    | 'newApplicationPush'
    | 'newApplicationEmail'
    | 'decisionPush'
    | 'decisionEmail';

  function handleToggle(field: PreferenceField) {
    if (!preferences) return;
    updatePreferences({
      newApplicationPush:
        field === 'newApplicationPush'
          ? !preferences.newApplicationPush
          : preferences.newApplicationPush,
      newApplicationEmail:
        field === 'newApplicationEmail'
          ? !preferences.newApplicationEmail
          : preferences.newApplicationEmail,
      decisionPush:
        field === 'decisionPush' ? !preferences.decisionPush : preferences.decisionPush,
      decisionEmail:
        field === 'decisionEmail' ? !preferences.decisionEmail : preferences.decisionEmail,
    });
  }

  return (
    <div className={styles.container}>
      <div className={styles.header}>
        <Link to="/watch-zones" className={styles.backLink}>
          Back to Watch Zones
        </Link>
      </div>

      <section className={styles.zonePropertiesSection}>
        <h2 className={styles.sectionTitle}>Zone Details</h2>

        <div className={styles.field}>
          <label htmlFor="zone-name" className={styles.fieldLabel}>
            Zone name
          </label>
          <input
            id="zone-name"
            type="text"
            className={styles.textInput}
            value={zoneEdit.name}
            onChange={(e) => zoneEdit.setName(e.target.value)}
            aria-label="Zone name"
          />
          {zoneEdit.nameError && (
            <p className={styles.fieldError}>{zoneEdit.nameError}</p>
          )}
        </div>

        {canDrawCustomShape && (
          <ShapeModeToggle mode={zoneEdit.shapeMode} onSelect={zoneEdit.setShapeMode} />
        )}

        {isCustomShape ? (
          <BoundaryMap
            centre={{ latitude: zone.latitude, longitude: zone.longitude }}
            vertices={drawing.vertices}
            isClosed={drawing.isClosed}
            onAddVertex={drawing.addVertex}
            onMoveVertex={drawing.moveVertex}
            onCloseRing={drawing.closeRing}
            onUndo={drawing.undo}
            onReset={drawing.reset}
          />
        ) : shapeLockedByTier ? (
          <p className={styles.lockedShapeNotice}>
            This zone uses a custom shape. Upgrade to Personal or Pro to view or edit it.
          </p>
        ) : (
          <RadiusPicker
            selectedMetres={zoneEdit.radiusMetres}
            onSelect={zoneEdit.setRadiusMetres}
          />
        )}

        <LargeZoneWarning isLarge={isLarge} />

        {!canDrawCustomShape && (
          <CustomShapeUpsell
            upgradeHref={appStoreUrl('web-watch-zone-edit-custom-shape')}
          />
        )}

        {zoneEdit.boundaryError && (
          <p className={styles.fieldError}>{zoneEdit.boundaryError}</p>
        )}

        <WorkTypesField
          tier={tier}
          selection={zoneEdit.workSelection}
          catalogStatus={workTags.status}
          catalog={workTags.catalog}
          retry={workTags.retry}
          onChange={zoneEdit.setWorkSelection}
        />

        {showZoneNotificationToggles && (
          <div className={styles.zoneNotifications}>
            <div className={styles.toggleRow}>
              <span className={styles.toggleRowLabel}>Push notifications</span>
              <Toggle
                checked={zoneEdit.pushEnabled}
                onChange={zoneEdit.setPushEnabled}
                label="Push notifications"
              />
            </div>
            <div className={styles.toggleRow}>
              <span className={styles.toggleRowLabel}>Instant emails</span>
              <Toggle
                checked={zoneEdit.emailInstantEnabled}
                onChange={zoneEdit.setEmailInstantEnabled}
                label="Instant emails"
              />
            </div>
          </div>
        )}

        {zoneEdit.isDirty && (
          <button
            type="button"
            className={styles.saveButton}
            onClick={zoneEdit.save}
            disabled={!zoneEdit.canSave || zoneEdit.isSaving}
            aria-label="Save zone changes"
          >
            {zoneEdit.isSaving ? 'Saving...' : 'Save'}
          </button>
        )}

        {zoneEdit.error && (
          <p className={styles.error}>{zoneEdit.error}</p>
        )}
      </section>

      {isLoading && <p className={styles.loading}>Loading...</p>}

      {error && <p className={styles.error}>{error}</p>}

      {preferences && (
        <section className={styles.preferencesSection}>
          <h2 className={styles.sectionTitle}>Notification Preferences</h2>

          <h3 className={styles.preferencesGroupTitle}>New applications</h3>
          <label className={styles.toggle}>
            <input
              type="checkbox"
              checked={preferences.newApplicationPush}
              onChange={() => handleToggle('newApplicationPush')}
              aria-label="New applications, push"
            />
            <span className={styles.toggleLabel}>Push</span>
          </label>

          <label className={styles.toggle}>
            <input
              type="checkbox"
              checked={preferences.newApplicationEmail}
              onChange={() => handleToggle('newApplicationEmail')}
              aria-label="New applications, email"
            />
            <span className={styles.toggleLabel}>Email</span>
          </label>

          <h3 className={styles.preferencesGroupTitle}>Decision updates</h3>
          <label className={styles.toggle}>
            <input
              type="checkbox"
              checked={preferences.decisionPush}
              onChange={() => handleToggle('decisionPush')}
              aria-label="Decision updates, push"
            />
            <span className={styles.toggleLabel}>Push</span>
          </label>

          <label className={styles.toggle}>
            <input
              type="checkbox"
              checked={preferences.decisionEmail}
              onChange={() => handleToggle('decisionEmail')}
              aria-label="Decision updates, email"
            />
            <span className={styles.toggleLabel}>Email</span>
          </label>
        </section>
      )}
    </div>
  );
}
