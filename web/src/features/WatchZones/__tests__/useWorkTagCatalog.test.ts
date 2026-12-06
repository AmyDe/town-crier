import { renderHook, act, waitFor } from '@testing-library/react';
import { describe, it, expect, beforeEach } from 'vitest';
import { resetWorkTagCatalogCache, useWorkTagCatalog } from '../useWorkTagCatalog';
import { SpyWorkTagCatalog } from './spies/spy-work-tag-catalog';
import { aWorkTagCatalog } from './fixtures/work-tag.fixtures';

describe('useWorkTagCatalog', () => {
  let spy: SpyWorkTagCatalog;

  beforeEach(() => {
    resetWorkTagCatalogCache();
    spy = new SpyWorkTagCatalog();
  });

  it('starts loading, then exposes the catalog', async () => {
    const { result } = renderHook(() => useWorkTagCatalog(spy));

    expect(result.current.status).toBe('loading');
    expect(result.current.catalog).toBeNull();

    await waitFor(() => expect(result.current.status).toBe('loaded'));
    expect(result.current.catalog).toEqual(aWorkTagCatalog());
  });

  it('makes one request for two consumers', async () => {
    const first = renderHook(() => useWorkTagCatalog(spy));
    const second = renderHook(() => useWorkTagCatalog(spy));

    await waitFor(() => expect(first.result.current.status).toBe('loaded'));
    await waitFor(() => expect(second.result.current.status).toBe('loaded'));
    expect(spy.fetchCatalogCalls).toBe(1);
  });

  it('reports failed when the fetch rejects', async () => {
    spy.fetchCatalogError = new Error('boom');

    const { result } = renderHook(() => useWorkTagCatalog(spy));

    await waitFor(() => expect(result.current.status).toBe('failed'));
    expect(result.current.catalog).toBeNull();
  });

  it('retry refetches after a failure and returns the catalog', async () => {
    spy.fetchCatalogError = new Error('boom');
    const { result } = renderHook(() => useWorkTagCatalog(spy));
    await waitFor(() => expect(result.current.status).toBe('failed'));
    spy.fetchCatalogError = null;

    let retried: unknown;
    await act(async () => {
      retried = await result.current.retry();
    });

    expect(retried).toEqual(aWorkTagCatalog());
    expect(result.current.status).toBe('loaded');
    expect(spy.fetchCatalogCalls).toBe(2);
  });

  it('retry resolves null when the fetch fails again', async () => {
    spy.fetchCatalogError = new Error('boom');
    const { result } = renderHook(() => useWorkTagCatalog(spy));
    await waitFor(() => expect(result.current.status).toBe('failed'));

    let retried: unknown = 'unset';
    await act(async () => {
      retried = await result.current.retry();
    });

    expect(retried).toBeNull();
    expect(result.current.status).toBe('failed');
  });

  it('reload with bypassCache refetches even when loaded', async () => {
    const { result } = renderHook(() => useWorkTagCatalog(spy));
    await waitFor(() => expect(result.current.status).toBe('loaded'));
    spy.fetchCatalogResult = aWorkTagCatalog({ version: 2 });

    await act(async () => {
      await result.current.reload({ bypassCache: true });
    });

    expect(spy.fetchCatalogCalls).toBe(2);
    expect(result.current.catalog?.version).toBe(2);
  });
});
