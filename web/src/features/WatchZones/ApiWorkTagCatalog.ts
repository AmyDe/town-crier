import type { ApiClient } from '../../api/client';
import type { WorkTagCatalog } from '../../domain/types';
import type { WorkTagCatalogPort } from '../../domain/ports/work-tag-catalog-port';
import { workTagsApi } from '../../api/workTags';

export class ApiWorkTagCatalog implements WorkTagCatalogPort {
  private readonly api: ReturnType<typeof workTagsApi>;

  constructor(client: ApiClient) {
    this.api = workTagsApi(client);
  }

  fetchCatalog(): Promise<WorkTagCatalog> {
    return this.api.getWorkTags();
  }
}
