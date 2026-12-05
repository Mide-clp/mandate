/**
 * Controls queries (stack skill thunks). Keyed under 'controls' so the event stream's controls events (entity
 * controls) refresh them; a pause also refreshes the settings list (the top bar mark reads it), the queue and Needs
 * you. Writes are pessimistic: the switch flips when the core answers.
 */
import { createQuery, createMutation, useQueryClient } from '@tanstack/svelte-query';
import { keys } from '#lib/query/keys';
import { getControls, getStage, postStage, type StageKey } from './api';

export const controlsKey = () => ['controls', 'board'] as const;
export const stageKey = (k: StageKey) => ['controls', 'stage', k] as const;

export const useControls = (enabled: () => boolean = () => true) =>
  createQuery(() => ({ queryKey: controlsKey(), queryFn: getControls, staleTime: 5000, enabled: enabled() }));
export const useStage = (key: () => StageKey) => createQuery(() => ({ queryKey: stageKey(key()), queryFn: () => getStage(key()), staleTime: 5000 }));

export const useStageWrite = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: ({ key, paused }: { key: StageKey; paused: boolean }) => postStage(key, paused),
    onSettled: () => {
      for (const k of [['controls'], keys.settings.all(), keys.job.all(), keys.needs_you.all(), ['signoff'], ['stages']]) qc.invalidateQueries({ queryKey: k });
    },
  }));
};
