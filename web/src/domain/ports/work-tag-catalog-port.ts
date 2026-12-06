import type { WorkTagCatalog } from '../types';

export interface WorkTagCatalogPort {
  fetchCatalog(): Promise<WorkTagCatalog>;
}
