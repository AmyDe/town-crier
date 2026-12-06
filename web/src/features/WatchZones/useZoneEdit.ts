import { useState, useCallback } from 'react';
import type { WatchZoneSummary, UpdateWatchZoneRequest, WatchZoneBoundary } from '../../domain/types';
import type { WatchZoneRepository } from '../../domain/ports/watch-zone-repository';
import type { ShapeMode } from './ShapeModeToggle';
import { MISSING_BOUNDARY_ERROR, watchZoneErrorMessage } from './watchZoneErrorMessage';
import { selectionDiffers, workKeysForRequest, type WorkSelection } from './workTagSelection';
import { handleWorkTagSaveError, type WorkTagEditOptions } from './workTagSaveError';

function shapeModeOf(boundary: WatchZoneBoundary | null): ShapeMode {
  return boundary ? 'custom' : 'circle';
}

/** JSON.stringify comparison is sound because both sides come from the same wire shape. */
function boundariesEqual(a: WatchZoneBoundary | null, b: WatchZoneBoundary | null): boolean {
  return JSON.stringify(a) === JSON.stringify(b);
}

export function useZoneEdit(
  repository: WatchZoneRepository,
  zone: WatchZoneSummary,
  currentBoundary?: WatchZoneBoundary | null,
  workTags?: WorkTagEditOptions,
) {
  const [baselineName, setBaselineName] = useState(zone.name);
  const [baselineRadius, setBaselineRadius] = useState(zone.radiusMetres);
  const [baselinePushEnabled, setBaselinePushEnabled] = useState(zone.pushEnabled);
  const [baselineEmailInstantEnabled, setBaselineEmailInstantEnabled] = useState(
    zone.emailInstantEnabled,
  );
  const [baselineBoundary, setBaselineBoundary] = useState<WatchZoneBoundary | null>(
    zone.boundary,
  );
  const [baselineWork, setBaselineWork] = useState<WorkSelection>(() => ({
    tags: zone.workTags,
    groups: zone.workTagGroups,
  }));
  const [workSelection, setWorkSelection] = useState<WorkSelection>(baselineWork);
  const [name, setName] = useState(zone.name);
  const [radiusMetres, setRadiusMetres] = useState(zone.radiusMetres);
  const [pushEnabled, setPushEnabled] = useState(zone.pushEnabled);
  const [emailInstantEnabled, setEmailInstantEnabled] = useState(zone.emailInstantEnabled);
  const [shapeMode, setShapeMode] = useState<ShapeMode>(() => shapeModeOf(zone.boundary));
  const [isSaving, setIsSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const nameError = name.trim() === '' ? 'Zone name is required' : null;

  const effectiveBoundary = shapeMode === 'custom' ? (currentBoundary ?? null) : null;

  const boundaryError =
    shapeMode === 'custom' && effectiveBoundary === null ? MISSING_BOUNDARY_ERROR : null;

  const baselineShapeMode = shapeModeOf(baselineBoundary);
  const boundaryDirty =
    shapeMode !== baselineShapeMode ||
    (shapeMode === 'custom' && !boundariesEqual(effectiveBoundary, baselineBoundary));

  const workDirty = selectionDiffers(workSelection, baselineWork);

  const isDirty =
    workDirty ||
    name !== baselineName ||
    radiusMetres !== baselineRadius ||
    pushEnabled !== baselinePushEnabled ||
    emailInstantEnabled !== baselineEmailInstantEnabled ||
    boundaryDirty;

  const canSave = isDirty && nameError === null && boundaryError === null;

  const save = useCallback(async () => {
    if (!isDirty || boundaryError !== null) return;

    const data: UpdateWatchZoneRequest = {
      ...(name !== baselineName && { name }),
      ...(radiusMetres !== baselineRadius && { radiusMetres }),
      ...(pushEnabled !== baselinePushEnabled && { pushEnabled }),
      ...(emailInstantEnabled !== baselineEmailInstantEnabled && { emailInstantEnabled }),
      // Omitted when unchanged; explicit null reverts to a circle.
      ...(boundaryDirty && { boundary: effectiveBoundary }),
      ...(workDirty && workKeysForRequest(workSelection, workTags?.catalog ?? null)),
    };

    setIsSaving(true);
    setError(null);
    try {
      const updated = await repository.updateZone(zone.id, data);
      setBaselineName(updated.name);
      setBaselineRadius(updated.radiusMetres);
      setBaselinePushEnabled(updated.pushEnabled);
      setBaselineEmailInstantEnabled(updated.emailInstantEnabled);
      setBaselineBoundary(updated.boundary);
      const savedWork = { tags: updated.workTags, groups: updated.workTagGroups };
      setBaselineWork(savedWork);
      setWorkSelection(savedWork);
      setName(updated.name);
      setRadiusMetres(updated.radiusMetres);
      setPushEnabled(updated.pushEnabled);
      setEmailInstantEnabled(updated.emailInstantEnabled);
      setShapeMode(shapeModeOf(updated.boundary));
      setIsSaving(false);
    } catch (err: unknown) {
      setIsSaving(false);
      if (handleWorkTagSaveError(err, workTags)) return;
      setError(watchZoneErrorMessage(err));
    }
  }, [
    isDirty,
    boundaryError,
    name,
    radiusMetres,
    pushEnabled,
    emailInstantEnabled,
    boundaryDirty,
    effectiveBoundary,
    workDirty,
    workSelection,
    workTags,
    baselineName,
    baselineRadius,
    baselinePushEnabled,
    baselineEmailInstantEnabled,
    zone.id,
    repository,
  ]);

  return {
    name,
    setName,
    radiusMetres,
    setRadiusMetres,
    pushEnabled,
    setPushEnabled,
    emailInstantEnabled,
    setEmailInstantEnabled,
    shapeMode,
    setShapeMode,
    workSelection,
    setWorkSelection,
    isDirty,
    isSaving,
    error,
    nameError,
    boundaryError,
    canSave,
    save,
  };
}
