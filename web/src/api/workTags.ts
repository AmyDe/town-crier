import type { ApiClient } from './client';
import type { WorkTagCatalog } from '../domain/types';

export function workTagsApi(client: ApiClient) {
  return {
    getWorkTags: () => client.get<WorkTagCatalog>('/v1/work-tags'),
  };
}
