import { useState } from 'react';
import { Link } from 'react-router';
import type { WatchZoneRepository } from '../../domain/ports/watch-zone-repository';
import type { WorkTagCatalogPort } from '../../domain/ports/work-tag-catalog-port';
import type { SubscriptionTier } from '../../domain/types';
import { workFilterSummary } from '../../domain/workTagCatalog';
import { useWorkTagCatalog } from './useWorkTagCatalog';
import { useWatchZones } from './useWatchZones';
import { EmptyState } from '../../components/EmptyState/EmptyState';
import { ConfirmDialog } from '../../components/ConfirmDialog/ConfirmDialog';
import styles from './WatchZoneListPage.module.css';

interface Props {
  repository: WatchZoneRepository;
  workTagCatalog: WorkTagCatalogPort;
  /** Leave undefined while the tier is unknown; the "(off)" marker is only shown for a known non-Pro tier. */
  tier?: SubscriptionTier;
}

function formatRadius(metres: number): string {
  if (metres >= 1000) {
    const km = Math.round((metres / 1000) * 10) / 10;
    return `${km} km`;
  }
  return `${Math.round(metres)} m`;
}

export function WatchZoneListPage({ repository, workTagCatalog, tier }: Props) {
  const workTags = useWorkTagCatalog(workTagCatalog);
  const { zones, isLoading, error, deleteZone } = useWatchZones(repository);
  const [deleteTarget, setDeleteTarget] = useState<string | null>(null);

  async function handleConfirmDelete() {
    if (deleteTarget) {
      await deleteZone(deleteTarget);
      setDeleteTarget(null);
    }
  }

  return (
    <div className={styles.container}>
      <div className={styles.header}>
        <h1 className={styles.title}>Watch Zones</h1>
        {!isLoading && zones.length > 0 && (
          <Link to="/watch-zones/new" className={styles.createButton}>
            Create Watch Zone
          </Link>
        )}
      </div>

      {isLoading && <p>Loading...</p>}

      {error && <p className={styles.error}>{error}</p>}

      {!isLoading && !error && zones.length === 0 && (
        <>
          <EmptyState
            title="No watch zones yet"
            message="Create a watch zone to start monitoring planning applications in your area."
            icon="📍"
          />
          <div className={styles.emptyAction}>
            <Link to="/watch-zones/new" className={styles.createLink}>
              Create your first watch zone
            </Link>
          </div>
        </>
      )}

      {zones.length > 0 && (
        <ul className={styles.list}>
          {zones.map((zone) => (
            <li key={zone.id} className={styles.card}>
              <div className={styles.cardContent}>
                <div className={styles.zoneNameRow}>
                  <h2 className={styles.zoneName}>{zone.name}</h2>
                  {zone.paused && (
                    <span
                      className={styles.pausedBadge}
                      data-testid="zone-paused-badge"
                      title="This area is paused because it's over your plan's zone limit. Upgrade for more zones."
                    >
                      <svg
                        data-testid="pause-icon"
                        width="12"
                        height="12"
                        viewBox="0 0 16 16"
                        fill="none"
                        stroke="currentColor"
                        strokeWidth="1.5"
                        strokeLinecap="round"
                        aria-hidden="true"
                      >
                        <path d="M5.5 3.5V12.5" />
                        <path d="M10.5 3.5V12.5" />
                      </svg>
                      Paused
                    </span>
                  )}
                </div>
                <p className={styles.zoneRadius}>
                  {zone.boundary !== null ? 'Custom shape' : formatRadius(zone.radiusMetres)}
                </p>
                {(zone.workTags.length > 0 || zone.workTagGroups.length > 0) && (
                  <p className={styles.zoneWorkTypes}>
                    Trade filters:{' '}
                    {workFilterSummary(zone.workTags, zone.workTagGroups, workTags.catalog)}
                    {tier !== undefined && tier !== 'Pro' && ' (off)'}
                  </p>
                )}
              </div>
              <div className={styles.cardActions}>
                <Link to={`/watch-zones/${zone.id}`} className={styles.editLink}>
                  Edit
                </Link>
                <button
                  className={styles.deleteButton}
                  onClick={() => setDeleteTarget(zone.id)}
                >
                  Delete
                </button>
              </div>
            </li>
          ))}
        </ul>
      )}

      <ConfirmDialog
        open={deleteTarget !== null}
        title="Delete Watch Zone"
        message="Are you sure you want to delete this watch zone? This action cannot be undone."
        confirmLabel="Confirm"
        onConfirm={handleConfirmDelete}
        onCancel={() => setDeleteTarget(null)}
      />
    </div>
  );
}
