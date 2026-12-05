/**
 * The shared table feature set, declared once (tables skill). Not in the set: column visibility (no column picker),
 * pagination, column ordering and resizing, TanStack grouping (groups have a fixed order and a median row, so the
 * Table component groups from the declaration).
 */
import {
  tableFeatures, rowSortingFeature, columnFilteringFeature, rowSelectionFeature, rowExpandingFeature,
  createSortedRowModel, createFilteredRowModel, sortFn_basic, sortFn_alphanumeric, sortFn_text, sortFn_datetime, filterFn_equals,
} from '@tanstack/svelte-table';

export const features = tableFeatures({
  rowSortingFeature, columnFilteringFeature, rowSelectionFeature, rowExpandingFeature,
  sortedRowModel: createSortedRowModel(), filteredRowModel: createFilteredRowModel(),
  sortFns: { basic: sortFn_basic, alphanumeric: sortFn_alphanumeric, text: sortFn_text, datetime: sortFn_datetime }, filterFns: { equals: filterFn_equals },
});
