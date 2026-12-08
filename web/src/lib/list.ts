// Your list: the coins a signed-in wallet added and follows. Mandate never adds a coin itself.
// GET /api/list, POST /api/list {coin}, DELETE /api/list/{mint}. Each route answers with the current list.
import { api, send } from './api';

export type ListRow = {
  mint: string;
  symbol: string;
  name?: string;
  added_at: string;
  /** Absent when Mandate had no price for the coin on the day it was added. */
  added_price?: number | null;
  price?: number | null;
  /** The price's move since the add, in percent (12 is 12%). Absent when a price is not known. */
  move_pct?: number | null;
  /** none, writing, ready, or dead. dead: no note, and Mandate does not research the coin (no live market, or delisted). */
  state: string;
};
export type YourList = { rows: ListRow[]; limit: number };

export const getList = () => api<YourList>('/api/list');
export const addToList = (coin: string) => api<YourList>('/api/list', send('POST', { coin }));
export const removeFromList = (mint: string) => api<YourList>(`/api/list/${encodeURIComponent(mint)}`, send('DELETE'));
