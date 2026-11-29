import type {
  ApplicationsBrowsePort,
  ApplicationsBrowseQuery,
  ApplicationsPageResult,
} from '../../../../domain/ports/applications-browse-port';
import type { WatchZoneId } from '../../../../domain/types';

/** `unreadTotal` is decoupled from `fetchByZone` pages so tests can prove the chip count is whole-zone. */
export class SpyApplicationsBrowsePort implements ApplicationsBrowsePort {
  fetchByZoneCalls: ApplicationsBrowseQuery[] = [];
  fetchByZoneResult: ApplicationsPageResult = { rows: [], nextCursor: null };
  fetchByZoneError: Error | null = null;
  fetchByZoneResponder:
    | ((query: ApplicationsBrowseQuery) => ApplicationsPageResult)
    | null = null;

  holdFetches = false;
  private heldFetches: ((result: ApplicationsPageResult) => void)[] = [];
  /** Held fetches whose signal aborts reject with an AbortError, as `fetch` does. */

  get heldFetchCount(): number {
    return this.heldFetches.length;
  }

  settleHeldFetch(result: ApplicationsPageResult = { rows: [], nextCursor: null }): void {
    const resolve = this.heldFetches.shift();
    if (!resolve) throw new Error('no held fetch');
    resolve(result);
  }

  /** Whole-zone unread total returned by `countUnread`. */
  unreadTotal = 0;
  countUnreadCalls: WatchZoneId[] = [];

  async fetchByZone(query: ApplicationsBrowseQuery): Promise<ApplicationsPageResult> {
    this.fetchByZoneCalls.push(query);
    if (this.holdFetches) {
      return new Promise((resolve, reject) => {
        this.heldFetches.push(resolve);
        query.signal?.addEventListener('abort', () => {
          reject(new DOMException('The operation was aborted.', 'AbortError'));
        });
      });
    }
    if (this.fetchByZoneResponder) {
      return this.fetchByZoneResponder(query);
    }
    if (this.fetchByZoneError) {
      throw this.fetchByZoneError;
    }
    return this.fetchByZoneResult;
  }

  async countUnread(zoneId: WatchZoneId): Promise<number> {
    this.countUnreadCalls.push(zoneId);
    return this.unreadTotal;
  }
}
