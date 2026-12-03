/** table (S5): Sheet is the platform's one table (sortable columns, sticky head, row cursor); sorting helpers for apps
 *  that sort on the server or outside the table. */
export { default as Sheet, type SheetColumn } from '../components/Sheet.svelte';
export { sortRows, nextSort, compareValues, type SortDir, type SortState, type SortValue } from './sort';
