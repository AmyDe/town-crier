import type { WorkTagCatalog } from '../../domain/types';
import { groupsCovering, knownGroups, knownTags } from '../../domain/workTagCatalog';

export interface WorkSelection {
  readonly tags: readonly string[];
  readonly groups: readonly string[];
}

export type PickerMode = 'simple' | 'advanced';

function toggled(keys: readonly string[], key: string): string[] {
  return keys.includes(key) ? keys.filter((k) => k !== key) : [...keys, key];
}

export function clearSelection(): WorkSelection {
  return { tags: [], groups: [] };
}

export function toggleGroup(selection: WorkSelection, groupKey: string): WorkSelection {
  return { ...selection, groups: toggled(selection.groups, groupKey) };
}

/** A tag covered by a selected group is locked: toggling it does nothing. */
export function toggleTag(
  selection: WorkSelection,
  tagKey: string,
  catalog: WorkTagCatalog,
): WorkSelection {
  if (isLocked(selection, tagKey, catalog)) return selection;
  return { ...selection, tags: toggled(selection.tags, tagKey) };
}

export function isLocked(
  selection: WorkSelection,
  tagKey: string,
  catalog: WorkTagCatalog,
): boolean {
  return groupsCovering(tagKey, selection.groups, catalog).length > 0;
}

export function lockingGroupLabels(
  selection: WorkSelection,
  tagKey: string,
  catalog: WorkTagCatalog,
): string[] {
  return groupsCovering(tagKey, selection.groups, catalog).map((g) => g.label);
}

export function uncoveredTagCount(selection: WorkSelection, catalog: WorkTagCatalog): number {
  const groups = knownGroups(selection.groups, catalog);
  return knownTags(selection.tags, catalog).filter(
    (tagKey) => groupsCovering(tagKey, groups, catalog).length === 0,
  ).length;
}

export function hasUncoveredTags(selection: WorkSelection, catalog: WorkTagCatalog): boolean {
  return uncoveredTagCount(selection, catalog) > 0;
}

export function initialMode(selection: WorkSelection, catalog: WorkTagCatalog): PickerMode {
  return hasUncoveredTags(selection, catalog) ? 'advanced' : 'simple';
}

function sameSet(a: readonly string[], b: readonly string[]): boolean {
  const setA = new Set(a);
  const setB = new Set(b);
  return setA.size === setB.size && [...setA].every((key) => setB.has(key));
}

export function selectionDiffers(a: WorkSelection, b: WorkSelection): boolean {
  return !sameSet(a.tags, b.tags) || !sameSet(a.groups, b.groups);
}

/** Request body fields for a selection, with keys missing from the catalog dropped. */
export function workKeysForRequest(
  selection: WorkSelection,
  catalog: WorkTagCatalog | null,
): { workTags: readonly string[]; workTagGroups: readonly string[] } {
  if (catalog === null) {
    return { workTags: selection.tags, workTagGroups: selection.groups };
  }
  return {
    workTags: knownTags(selection.tags, catalog),
    workTagGroups: knownGroups(selection.groups, catalog),
  };
}
