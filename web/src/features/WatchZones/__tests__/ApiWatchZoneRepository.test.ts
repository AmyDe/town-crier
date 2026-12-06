import { describe, it, expect, beforeEach } from 'vitest';
import type { ApiClient } from '../../../api/client';
import { ApiWatchZoneRepository } from '../ApiWatchZoneRepository';
import { aWatchZone, aWatchZoneBoundary } from './fixtures/watch-zone.fixtures';

class StubApiClient implements ApiClient {
  lastGetPath: string | null = null;
  getResult: unknown = null;

  lastPostPath: string | null = null;
  lastPostBody: unknown = null;
  postResult: unknown = null;

  lastPatchPath: string | null = null;
  lastPatchBody: unknown = null;
  patchResult: unknown = null;

  async get<T>(path: string): Promise<T> {
    this.lastGetPath = path;
    return this.getResult as T;
  }

  async getWithHeaders<T>(): Promise<{ body: T; headers: Headers }> {
    return { body: {} as T, headers: new Headers() };
  }

  async post<T>(path: string, body?: unknown): Promise<T> {
    this.lastPostPath = path;
    this.lastPostBody = body;
    return this.postResult as T;
  }

  async put(): Promise<void> {}

  async patch<T>(path: string, body?: unknown): Promise<T> {
    this.lastPatchPath = path;
    this.lastPatchBody = body;
    return this.patchResult as T;
  }

  async delete(): Promise<void> {}
}

describe('ApiWatchZoneRepository', () => {
  let stub: StubApiClient;
  let repository: ApiWatchZoneRepository;

  beforeEach(() => {
    stub = new StubApiClient();
    repository = new ApiWatchZoneRepository(stub);
  });

  it('maps a zone response without work tag fields to empty lists', async () => {
    const legacy: Record<string, unknown> = { ...aWatchZone() };
    delete legacy.workTags;
    delete legacy.workTagGroups;
    stub.getResult = { zones: [legacy] };
    stub.patchResult = { zone: legacy };
    stub.postResult = legacy;

    const [listed] = await repository.list();
    const updated = await repository.updateZone('zone-1', { name: 'x' });
    const created = await repository.create({
      name: 'x',
      latitude: 1,
      longitude: 1,
      radiusMetres: 1000,
    });

    for (const zone of [listed!, updated, created]) {
      expect(zone.workTags).toEqual([]);
      expect(zone.workTagGroups).toEqual([]);
    }
  });

  it('keeps work tag fields the server sends', async () => {
    stub.patchResult = { zone: { ...aWatchZone(), workTags: ['a'], workTagGroups: ['g'] } };

    const updated = await repository.updateZone('zone-1', { name: 'x' });

    expect(updated.workTags).toEqual(['a']);
    expect(updated.workTagGroups).toEqual(['g']);
  });

  it('calls PATCH /v1/me/watch-zones/{zoneId} with the update data', async () => {
    const updated = aWatchZone({ name: 'Office' });
    stub.patchResult = { zone: updated };

    const result = await repository.updateZone('zone-1', { name: 'Office' });

    expect(stub.lastPatchPath).toBe('/v1/me/watch-zones/zone-1');
    expect(stub.lastPatchBody).toEqual({ name: 'Office' });
    expect(result).toEqual(updated);
  });

  describe('boundary field', () => {
    it('list() returns each zone with its boundary field, null and Polygon alike', async () => {
      const circleZone = aWatchZone({ boundary: null });
      const customShapeZone = aWatchZone({
        id: circleZone.id,
        name: 'Office',
        boundary: aWatchZoneBoundary(),
      });
      stub.getResult = { zones: [circleZone, customShapeZone] };

      const result = await repository.list();

      expect(result).toEqual([circleZone, customShapeZone]);
    });

    it('create() forwards a boundary in the request and returns the created zone unchanged', async () => {
      const boundary = aWatchZoneBoundary();
      const created = aWatchZone({ boundary });
      stub.postResult = created;

      const result = await repository.create({
        name: 'Home',
        latitude: 52.2053,
        longitude: 0.1218,
        radiusMetres: 2000,
        boundary,
      });

      expect(stub.lastPostPath).toBe('/v1/me/watch-zones');
      expect(stub.lastPostBody).toMatchObject({ boundary });
      expect(result).toEqual(created);
    });

    it('create() omits boundary from the request for a plain circle create', async () => {
      stub.postResult = aWatchZone();

      await repository.create({
        name: 'Home',
        latitude: 52.2053,
        longitude: 0.1218,
        radiusMetres: 2000,
      });

      const body = stub.lastPostBody as Record<string, unknown>;
      expect('boundary' in body).toBe(false);
    });

    it('updateZone() forwards the update data without adding a boundary key when the caller omits it', async () => {
      stub.patchResult = { zone: aWatchZone({ name: 'Office' }) };

      await repository.updateZone('zone-1', { name: 'Office' });

      const body = stub.lastPatchBody as Record<string, unknown>;
      expect('boundary' in body).toBe(false);
    });

    it('updateZone() passes an explicit null boundary through unchanged (revert to circle)', async () => {
      stub.patchResult = { zone: aWatchZone({ boundary: null }) };

      await repository.updateZone('zone-1', { boundary: null });

      expect(stub.lastPatchBody).toEqual({ boundary: null });
    });

    it('updateZone() passes a new boundary value through unchanged (set/replace shape)', async () => {
      const boundary = aWatchZoneBoundary();
      stub.patchResult = { zone: aWatchZone({ boundary }) };

      await repository.updateZone('zone-1', { boundary });

      expect(stub.lastPatchBody).toEqual({ boundary });
    });
  });
});
