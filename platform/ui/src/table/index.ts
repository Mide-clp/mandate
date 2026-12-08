/** Sheet is the one table of the platform (sortable columns, sticky head, row cursor).
 *  The sorting helpers are for apps that sort on the server or outside the table. */
export { default as Sheet, type SheetColumn } from '../components/Sheet.svelte';
export { sortRows, nextSort, compareValues, type SortDir, type SortState, type SortValue } from './sort';
