import type { WorkTagCatalog, WorkTagGroup } from './types';

/** Selected tag keys that exist in the catalog, in catalog tag order. */
export function knownTags(keys: readonly string[], catalog: WorkTagCatalog): string[] {
  return catalog.tags.map((t) => t.key).filter((key) => keys.includes(key));
}

/** Selected group keys that exist in the catalog, in catalog display order. */
export function knownGroups(keys: readonly string[], catalog: WorkTagCatalog): string[] {
  return catalog.groups.map((g) => g.key).filter((key) => keys.includes(key));
}

/** The selected groups whose members include the tag, in display order. */
export function groupsCovering(
  tagKey: string,
  selectedGroupKeys: readonly string[],
  catalog: WorkTagCatalog,
): WorkTagGroup[] {
  return catalog.groups.filter(
    (group) => selectedGroupKeys.includes(group.key) && group.tags.includes(tagKey),
  );
}

/**
 * Row value for a zone's work filter: "All", up to two labels joined with ", ",
 * then " +N" for the rest. Without a catalog it degrades to "N picked".
 */
export function workFilterSummary(
  tags: readonly string[],
  groups: readonly string[],
  catalog: WorkTagCatalog | null,
): string {
  if (catalog === null) {
    const count = tags.length + groups.length;
    return count === 0 ? 'All' : `${count} picked`;
  }

  const groupKeys = knownGroups(groups, catalog);
  const groupLabels = catalog.groups.filter((g) => groupKeys.includes(g.key)).map((g) => g.label);
  const tagLabels = catalog.tags
    .filter(
      (t) =>
        tags.includes(t.key) && groupsCovering(t.key, groupKeys, catalog).length === 0,
    )
    .map((t) => t.label);

  const labels = [...groupLabels, ...tagLabels];
  if (labels.length === 0) return 'All';
  if (labels.length <= 2) return labels.join(', ');
  return `${labels.slice(0, 2).join(', ')} +${labels.length - 2}`;
}
