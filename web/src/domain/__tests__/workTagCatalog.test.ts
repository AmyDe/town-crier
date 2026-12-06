import { describe, it, expect } from 'vitest';
import {
  groupsCovering,
  knownGroups,
  knownTags,
  workFilterSummary,
} from '../workTagCatalog';
import { aWorkTagCatalog } from '../../features/WatchZones/__tests__/fixtures/work-tag.fixtures';

const catalog = aWorkTagCatalog();

describe('workFilterSummary', () => {
  it('says All when nothing is selected', () => {
    expect(workFilterSummary([], [], catalog)).toBe('All');
  });

  it('shows a single label', () => {
    expect(workFilterSummary([], ['builders'], catalog)).toBe('Builders');
  });

  it('joins two labels with a comma', () => {
    expect(workFilterSummary([], ['tree_surgeons', 'builders'], catalog)).toBe(
      'Builders, Tree surgeons',
    );
  });

  it('appends +N for more than two labels', () => {
    expect(
      workFilterSummary(['new_dwelling'], ['builders', 'tree_surgeons', 'solar_installers'], catalog),
    ).toBe('Builders, Tree surgeons +2');
  });

  it('drops keys that are not in the catalog', () => {
    expect(workFilterSummary(['gone_tag'], ['gone_group', 'builders'], catalog)).toBe('Builders');
    expect(workFilterSummary(['gone_tag'], ['gone_group'], catalog)).toBe('All');
  });

  it('does not repeat tags covered by a selected group', () => {
    expect(workFilterSummary(['rear_extension'], ['builders'], catalog)).toBe('Builders');
  });

  it('lists groups before tags, with tags in catalog order', () => {
    expect(workFilterSummary(['solar_panels', 'new_dwelling'], ['tree_surgeons'], catalog)).toBe(
      'Tree surgeons, New dwellings +1',
    );
    expect(workFilterSummary(['new_dwelling', 'tree_work'], [], catalog)).toBe(
      'Tree work, New dwellings',
    );
  });

  it('falls back to a raw count when the catalog is not loaded', () => {
    expect(workFilterSummary(['a', 'b'], ['c'], null)).toBe('3 picked');
    expect(workFilterSummary([], [], null)).toBe('All');
  });
});

describe('catalog lookups', () => {
  it('knownTags keeps only catalog tags, in catalog order', () => {
    expect(knownTags(['new_dwelling', 'nope', 'rear_extension'], catalog)).toEqual([
      'rear_extension',
      'new_dwelling',
    ]);
  });

  it('knownGroups keeps only catalog groups, in display order', () => {
    expect(knownGroups(['tree_surgeons', 'nope', 'builders'], catalog)).toEqual([
      'builders',
      'tree_surgeons',
    ]);
  });

  it('groupsCovering returns the selected groups that contain the tag, in display order', () => {
    const covering = groupsCovering('loft_conversion', ['solar_installers', 'builders'], catalog);
    expect(covering.map((g) => g.label)).toEqual(['Builders', 'Solar installers']);
    expect(groupsCovering('loft_conversion', ['tree_surgeons'], catalog)).toEqual([]);
  });
});
