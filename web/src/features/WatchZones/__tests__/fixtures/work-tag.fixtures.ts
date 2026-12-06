import type { WorkTagCatalog } from '../../../../domain/types';

/** Mirrors the shape of `GET /v1/work-tags`; keys and labels are test data, not production vocabulary. */
export function aWorkTagCatalog(overrides?: Partial<WorkTagCatalog>): WorkTagCatalog {
  return {
    version: 1,
    tags: [
      { key: 'rear_extension', label: 'Rear extensions' },
      { key: 'loft_conversion', label: 'Loft conversions' },
      { key: 'tree_work', label: 'Tree work' },
      { key: 'solar_panels', label: 'Solar panels' },
      { key: 'new_dwelling', label: 'New dwellings' },
    ],
    groups: [
      { key: 'builders', label: 'Builders', tags: ['rear_extension', 'loft_conversion'] },
      { key: 'tree_surgeons', label: 'Tree surgeons', tags: ['tree_work'] },
      { key: 'solar_installers', label: 'Solar installers', tags: ['solar_panels', 'loft_conversion'] },
    ],
    ...overrides,
  };
}
