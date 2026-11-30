import { useState, useEffect, useRef, useCallback, useMemo } from 'react';
import type {
  ApplicationStatus,
  ClusterMember,
  MapCluster,
  PlanningApplication,
  WatchZoneId,
  WatchZoneSummary,
} from '../../domain/types';
import type { MapBounds, MapPort } from '../../domain/ports/map-port';
import { extractErrorMessage } from '../../utils/extractErrorMessage';
import { isAbortError } from '../../utils/isAbortError';

const REGION_DEBOUNCE_MS = 250;

interface MapRegion {
  readonly bounds: MapBounds;
  readonly zoom: number;
}

export function useMapData(port: MapPort) {
  const [zones, setZones] = useState<readonly WatchZoneSummary[]>([]);
  const [selectedZoneId, setSelectedZoneId] = useState<WatchZoneId | null>(null);
  const [clusters, setClusters] = useState<readonly MapCluster[]>([]);
  const [selectedStatusFilter, setSelectedStatusFilter] = useState<ApplicationStatus | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [isFetchingClusters, setIsFetchingClusters] = useState(false);
  const inFlightClustersRef = useRef(0);
  const isMountedRef = useRef(true);

  // Refs let the stable, debounced region handler read the latest zone/filter
  // without being recreated (which would detach Leaflet's event listeners).
  const selectedZoneIdRef = useRef<WatchZoneId | null>(null);
  selectedZoneIdRef.current = selectedZoneId;
  const statusFilterRef = useRef<ApplicationStatus | null>(null);
  statusFilterRef.current = selectedStatusFilter;
  const regionRef = useRef<MapRegion | null>(null);
  const debounceRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const clustersAbortRef = useRef<AbortController | null>(null);

  const selectedZone = useMemo(
    () => zones.find((z) => z.id === selectedZoneId) ?? null,
    [zones, selectedZoneId],
  );

  useEffect(() => {
    let cancelled = false;
    (async () => {
      setIsLoading(true);
      setError(null);
      try {
        const loaded = await port.fetchMyZones();
        if (cancelled) return;
        setZones(loaded);
        setSelectedZoneId(loaded[0]?.id ?? null);
      } catch (err: unknown) {
        if (!cancelled) setError(extractErrorMessage(err));
      } finally {
        if (!cancelled) setIsLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [port]);

  const fetchClusters = useCallback(
    async (zoneId: WatchZoneId, region: MapRegion, status: ApplicationStatus | null) => {
      clustersAbortRef.current?.abort();
      const controller = new AbortController();
      clustersAbortRef.current = controller;
      inFlightClustersRef.current += 1;
      setIsFetchingClusters(true);
      try {
        const result = await port.fetchClusters(
          zoneId,
          region.bounds,
          region.zoom,
          status,
          controller.signal,
        );
        setClusters(result);
        setError(null);
      } catch (err: unknown) {
        if (isAbortError(err)) return;
        // A transient pan/zoom refetch failure keeps the last good clusters
        // rather than blanking the map; surface an error only when there is
        // nothing to show yet.
        setClusters((prev) => {
          if (prev.length === 0) setError(extractErrorMessage(err));
          return prev;
        });
      } finally {
        inFlightClustersRef.current -= 1;
        if (isMountedRef.current) setIsFetchingClusters(inFlightClustersRef.current > 0);
      }
    },
    [port],
  );

  const onRegionChange = useCallback(
    (bounds: MapBounds, zoom: number) => {
      regionRef.current = { bounds, zoom };
      if (debounceRef.current) clearTimeout(debounceRef.current);
      debounceRef.current = setTimeout(() => {
        const zoneId = selectedZoneIdRef.current;
        const region = regionRef.current;
        if (zoneId && region) {
          void fetchClusters(zoneId, region, statusFilterRef.current);
        }
      }, REGION_DEBOUNCE_MS);
    },
    [fetchClusters],
  );

  const setStatusFilter = useCallback(
    (status: ApplicationStatus | null) => {
      setSelectedStatusFilter(status);
      const zoneId = selectedZoneIdRef.current;
      const region = regionRef.current;
      if (zoneId && region) {
        void fetchClusters(zoneId, region, status);
      }
    },
    [fetchClusters],
  );

  const selectZone = useCallback(
    (zone: WatchZoneSummary) => {
      setSelectedZoneId(zone.id);
      setSelectedStatusFilter(null);
      selectedZoneIdRef.current = zone.id;
      statusFilterRef.current = null;
      const region = regionRef.current;
      if (region) {
        void fetchClusters(zone.id, region, null);
      }
    },
    [fetchClusters],
  );

  const resolveMember = useCallback(
    async (member: ClusterMember): Promise<PlanningApplication | null> => {
      try {
        return await port.fetchApplicationByMember(member);
      } catch {
        return null;
      }
    },
    [port],
  );

  useEffect(() => {
    isMountedRef.current = true;
    return () => {
      isMountedRef.current = false;
      if (debounceRef.current) clearTimeout(debounceRef.current);
      clustersAbortRef.current?.abort();
    };
  }, []);

  return {
    zones,
    selectedZone,
    clusters,
    selectedStatusFilter,
    isLoading,
    isFetchingClusters,
    error,
    onRegionChange,
    setStatusFilter,
    selectZone,
    resolveMember,
  };
}
