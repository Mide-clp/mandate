/**
 * A stage's daily AI budget write (migration 0033): PUT /api/controls/{stage}/budget {usd}. Kept apart from query.ts
 * so the per stage pages branch and this one never edit the same lines. Pessimistic like the switches: the meter moves
 * when the core answers. Refreshes the controls (board and each stage), the settings list and the queue, whose held
 * rows read the budgets.
 */
import { createMutation, useQueryClient } from '@tanstack/svelte-query';
import { keys } from '#lib/query/keys';
import { putStageBudget, type StageKey } from './api';

export const useBudgetWrite = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: ({ key, usd }: { key: StageKey; usd: number }) => putStageBudget(key, usd),
    onSettled: () => {
      for (const k of [['controls'], keys.settings.all(), keys.job.all(), ['stages']]) qc.invalidateQueries({ queryKey: k });
    },
  }));
};

/** Reads an amount the operator typed: "0.2", "$0.20", "1"; null when it is not dollars with up to three decimals. */
export function parseUsd(text: string): number | null {
  const t = text.trim().replace(/^\$/, '');
  if (!/^\d+(\.\d{1,3})?$/.test(t) && !/^\.\d{1,3}$/.test(t)) return null;
  const n = Number(t);
  return Number.isFinite(n) ? n : null;
}
