/**
 * The Research ratings band (components/Ticker, ink look, moving when it outruns the width): asset, evidence score
 * out of 100, the chance it is right, the day it was rated. Today's ratings, or the latest ones when nothing was
 * rated today (the head says which).
 */
import { chanceCell } from '#lib/table/types';
import type { TickItem } from '#lib/components/Ticker.svelte';

type Rated = { id: string; name: string; score: number | null; chance: number | null; at: string };
const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
const DAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
const day = (iso: string) => { const d = new Date(iso); return `${DAYS[d.getUTCDay()]} ${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]}`; };
const fig = (n: number) => (Number.isInteger(n) ? String(n) : n.toFixed(1));

export function ratingTicks(items: Rated[], today: boolean): { items: TickItem[]; label: string; head: string; count: number; summary: string } {
  const head = today ? 'Rated today' : 'Latest ratings';
  return {
    label: head, head,
    count: items.length,
    items: items.map((i) => ({
      key: i.id, name: i.name, href: `/research/assets/${i.id}`,
      value: i.score === null ? undefined : fig(i.score), small: i.score === null ? undefined : '/100',
      change: i.chance === null ? undefined : chanceCell(i.chance), tail: day(i.at),
    })),
    summary: `${items.map((i) => `${i.name}, evidence strength ${i.score === null ? 'not given' : fig(i.score)} out of 100`).join('; ')}.`,
  };
}
