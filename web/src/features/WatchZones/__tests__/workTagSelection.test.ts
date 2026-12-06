import { describe, it, expect } from 'vitest';
import {
  clearSelection,
  hasUncoveredTags,
  initialMode,
  isLocked,
  lockingGroupLabels,
  selectionDiffers,
  toggleGroup,
  toggleTag,
  uncoveredTagCount,
  type WorkSelection,
} from '../workTagSelection';
import { aWorkTagCatalog } from './fixtures/work-tag.fixtures';

const catalog = aWorkTagCatalog();
const none: WorkSelection = { tags: [], groups: [] };

describe('workTagSelection', () => {
  it('a selected group locks its tags', () => {
    const selection = toggleGroup(none, 'builders');

    expect(isLocked(selection, 'rear_extension', catalog)).toBe(true);
    expect(isLocked(selection, 'tree_work', catalog)).toBe(false);
  });

  it('lists every locking group label in display order', () => {
    const selection: WorkSelection = { tags: [], groups: ['solar_installers', 'builders'] };

    expect(lockingGroupLabels(selection, 'loft_conversion', catalog)).toEqual([
      'Builders',
      'Solar installers',
    ]);
  });

  it('toggling a locked tag is a no-op', () => {
    const selection = toggleGroup(none, 'builders');

    expect(toggleTag(selection, 'rear_extension', catalog)).toEqual(selection);
  });

  it('toggles an unlocked tag on and off', () => {
    const on = toggleTag(none, 'tree_work', catalog);
    expect(on.tags).toEqual(['tree_work']);
    expect(toggleTag(on, 'tree_work', catalog).tags).toEqual([]);
  });

  it('an individually ticked tag survives its group being unticked', () => {
    let selection = toggleTag(none, 'rear_extension', catalog);
    selection = toggleGroup(selection, 'builders');
    expect(isLocked(selection, 'rear_extension', catalog)).toBe(true);

    selection = toggleGroup(selection, 'builders');

    expect(selection.tags).toEqual(['rear_extension']);
    expect(isLocked(selection, 'rear_extension', catalog)).toBe(false);
  });

  it('clearSelection empties both lists', () => {
    expect(clearSelection()).toEqual({ tags: [], groups: [] });
  });

  it('counts tags no selected group covers', () => {
    const selection: WorkSelection = {
      tags: ['rear_extension', 'tree_work', 'gone_tag'],
      groups: ['builders'],
    };

    expect(uncoveredTagCount(selection, catalog)).toBe(1);
    expect(hasUncoveredTags(selection, catalog)).toBe(true);
    expect(hasUncoveredTags({ tags: ['rear_extension'], groups: ['builders'] }, catalog)).toBe(false);
  });

  it('initialMode is simple unless there are uncovered tags', () => {
    expect(initialMode(none, catalog)).toBe('simple');
    expect(initialMode({ tags: ['rear_extension'], groups: ['builders'] }, catalog)).toBe('simple');
    expect(initialMode({ tags: ['tree_work'], groups: ['builders'] }, catalog)).toBe('advanced');
  });

  it('selectionDiffers compares as sets, ignoring order and duplicates', () => {
    const a: WorkSelection = { tags: ['a', 'b'], groups: ['x', 'y'] };

    expect(selectionDiffers(a, { tags: ['b', 'a', 'a'], groups: ['y', 'x'] })).toBe(false);
    expect(selectionDiffers(a, { tags: ['a'], groups: ['x', 'y'] })).toBe(true);
    expect(selectionDiffers(a, { tags: ['a', 'b'], groups: ['x'] })).toBe(true);
  });
});
