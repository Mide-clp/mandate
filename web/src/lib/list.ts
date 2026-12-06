// Your list: the coins a signed-in wallet added and follows. Mandate never adds a coin itself.
// GET /api/list, POST /api/list {coin}, DELETE /api/list/{mint}; each answers the list as it now stands.
import { api, send } from './api';

export type ListRow = {
  mint: string;
  symbol: string;
  name?: string;
  added_at: string;
  /** Absent when Mandate had no price for the coin on the day it was added. */
  added_price?: number | null;
  price?: number | null;
  /** The price's move since it was added, in percent (12 is 12%); absent when either price is not known. */
  move_pct?: number | null;
  /** none, writing, ready, or dead: no note, and Mandate does not research the coin (no live market, or no longer listed). */
  state: string;
};
export type YourList = { rows: ListRow[]; limit: number };

export const getList = () => api<YourList>('/api/list');
export const addToList = (coin: string) => api<YourList>('/api/list', send('POST', { coin }));
export const removeFromList = (mint: string) => api<YourList>(`/api/list/${encodeURIComponent(mint)}`, send('DELETE'));
