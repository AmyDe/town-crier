import { useState, useCallback } from 'react';
import type { GeocodeResult, SubscriptionTier, WatchZoneBoundary } from '../../domain/types';
import type { WatchZoneRepository } from '../../domain/ports/watch-zone-repository';
import type { ShapeMode } from './ShapeModeToggle';
import { MISSING_BOUNDARY_ERROR, watchZoneErrorMessage } from './watchZoneErrorMessage';
import { clearSelection, workKeysForRequest, type WorkSelection } from './workTagSelection';
import { handleWorkTagSaveError, type WorkTagEditOptions } from './workTagSaveError';

type CreateStep = 'postcode' | 'details' | 'confirm';

interface CreateWatchZoneState {
  step: CreateStep;
  name: string;
  postcode: string;
  coordinates: GeocodeResult | null;
  radiusMetres: number;
  shapeMode: ShapeMode;
  workSelection: WorkSelection;
  isSaving: boolean;
  error: string | null;
}

export interface CreateWorkTagOptions extends WorkTagEditOptions {
  readonly tier: SubscriptionTier;
}

export function useCreateWatchZone(
  repository: WatchZoneRepository,
  navigate: (path: string) => void,
  workTags?: CreateWorkTagOptions,
) {
  const [state, setState] = useState<CreateWatchZoneState>({
    step: 'postcode',
    name: '',
    postcode: '',
    coordinates: null,
    radiusMetres: 2000,
    shapeMode: 'circle',
    workSelection: clearSelection(),
    isSaving: false,
    error: null,
  });

  const setGeocode = useCallback((result: GeocodeResult, enteredPostcode: string) => {
    setState(prev => ({
      ...prev,
      coordinates: result,
      postcode: enteredPostcode,
      step: 'details',
      error: null,
    }));
  }, []);

  const setName = useCallback((name: string) => {
    setState(prev => ({ ...prev, name, error: null }));
  }, []);

  const setRadiusMetres = useCallback((radiusMetres: number) => {
    setState(prev => ({ ...prev, radiusMetres }));
  }, []);

  const setShapeMode = useCallback((shapeMode: ShapeMode) => {
    setState(prev => ({ ...prev, shapeMode, error: null }));
  }, []);

  const setWorkSelection = useCallback((workSelection: WorkSelection) => {
    setState(prev => ({ ...prev, workSelection, error: null }));
  }, []);

  const confirmDetails = useCallback(
    (boundary?: WatchZoneBoundary | null) => {
      if (!state.name.trim()) {
        setState(prev => ({ ...prev, error: 'Please enter a name for this watch zone' }));
        return;
      }
      if (state.shapeMode === 'custom' && !boundary) {
        setState(prev => ({ ...prev, error: MISSING_BOUNDARY_ERROR }));
        return;
      }
      setState(prev => ({ ...prev, step: 'confirm', error: null }));
    },
    [state.name, state.shapeMode],
  );

  const save = useCallback(
    async (boundary?: WatchZoneBoundary | null) => {
      if (!state.coordinates) {
        setState(prev => ({ ...prev, error: 'Please look up a postcode first' }));
        return;
      }
      if (state.shapeMode === 'custom' && !boundary) {
        setState(prev => ({ ...prev, error: MISSING_BOUNDARY_ERROR }));
        return;
      }

      const { workSelection } = state;
      const sendWorkKeys =
        workTags?.tier === 'Pro' && (workSelection.tags.length > 0 || workSelection.groups.length > 0);

      setState(prev => ({ ...prev, isSaving: true, error: null }));
      try {
        await repository.create({
          name: state.name.trim(),
          latitude: state.coordinates.latitude,
          longitude: state.coordinates.longitude,
          radiusMetres: state.radiusMetres,
          ...(state.shapeMode === 'custom' && boundary ? { boundary } : {}),
          ...(sendWorkKeys ? workKeysForRequest(workSelection, workTags.catalog) : {}),
        });
        navigate('/watch-zones');
      } catch (err: unknown) {
        if (handleWorkTagSaveError(err, workTags)) {
          setState(prev => ({ ...prev, isSaving: false }));
          return;
        }
        const message = watchZoneErrorMessage(err);
        setState(prev => ({ ...prev, isSaving: false, error: message }));
      }
    },
    [state, workTags, repository, navigate],
  );

  return {
    ...state,
    setGeocode,
    setName,
    setRadiusMetres,
    setShapeMode,
    setWorkSelection,
    confirmDetails,
    save,
  };
}
