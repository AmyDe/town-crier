import { useCallback, useEffect, useState } from 'react';
import type { WorkTagCatalog } from '../../domain/types';
import type { WorkTagCatalogPort } from '../../domain/ports/work-tag-catalog-port';

type CatalogState =
  | { readonly status: 'loading'; readonly catalog: null }
  | { readonly status: 'loaded'; readonly catalog: WorkTagCatalog }
  | { readonly status: 'failed'; readonly catalog: null };

const LOADING: CatalogState = { status: 'loading', catalog: null };
const FAILED: CatalogState = { status: 'failed', catalog: null };

let cachedRequest: Promise<WorkTagCatalog> | null = null;

/** Clears the per-page-load cache. Tests only. */
export function resetWorkTagCatalogCache(): void {
  cachedRequest = null;
}

function request(port: WorkTagCatalogPort, bypassCache: boolean): Promise<WorkTagCatalog> {
  if (cachedRequest === null || bypassCache) {
    const pending = port.fetchCatalog();
    cachedRequest = pending;
    // A failed fetch must not poison the cache, or retry would replay the failure.
    pending.catch(() => {
      if (cachedRequest === pending) cachedRequest = null;
    });
  }
  return cachedRequest;
}

export interface WorkTagCatalogHandle {
  readonly status: CatalogState['status'];
  readonly catalog: WorkTagCatalog | null;
  /** Refetches after a failure; resolves the catalog, or null if it failed again. */
  retry: () => Promise<WorkTagCatalog | null>;
  reload: (options: { bypassCache: boolean }) => Promise<WorkTagCatalog | null>;
}

/**
 * Loads the work tag catalog once per page load, shared by every consumer.
 * Never throws; failure is the `failed` status.
 */
export function useWorkTagCatalog(port: WorkTagCatalogPort): WorkTagCatalogHandle {
  const [state, setState] = useState<CatalogState>(LOADING);

  const load = useCallback(
    async (bypassCache: boolean): Promise<WorkTagCatalog | null> => {
      setState(LOADING);
      try {
        const catalog = await request(port, bypassCache);
        setState({ status: 'loaded', catalog });
        return catalog;
      } catch {
        setState(FAILED);
        return null;
      }
    },
    [port],
  );

  useEffect(() => {
    let cancelled = false;
    request(port, false).then(
      (catalog) => {
        if (!cancelled) setState({ status: 'loaded', catalog });
      },
      () => {
        if (!cancelled) setState(FAILED);
      },
    );
    return () => {
      cancelled = true;
    };
  }, [port]);

  const retry = useCallback(() => load(true), [load]);
  const reload = useCallback(
    (options: { bypassCache: boolean }) => load(options.bypassCache),
    [load],
  );

  return { status: state.status, catalog: state.catalog, retry, reload };
}
