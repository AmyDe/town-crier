import type { WorkTagCatalog } from '../../../../domain/types';
import type { WorkTagCatalogPort } from '../../../../domain/ports/work-tag-catalog-port';
import { aWorkTagCatalog } from '../fixtures/work-tag.fixtures';

export class SpyWorkTagCatalog implements WorkTagCatalogPort {
  fetchCatalogCalls = 0;
  fetchCatalogResult: WorkTagCatalog = aWorkTagCatalog();
  fetchCatalogError: Error | null = null;

  async fetchCatalog(): Promise<WorkTagCatalog> {
    this.fetchCatalogCalls++;
    if (this.fetchCatalogError) {
      throw this.fetchCatalogError;
    }
    return this.fetchCatalogResult;
  }
}
