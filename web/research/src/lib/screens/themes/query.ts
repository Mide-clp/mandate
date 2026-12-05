/**
 * Theme queries (stack skill thunks). Keyed under 'themes', not the narration entity 'theme': the event bridge patches
 * ['theme', id] with an event's payload, which is not a theme page; it queues 'themes' instead (lib/events/bridge.ts), so a
 * theme found, drafted, adopted or flipped refreshes the list and its page. Verbs are pessimistic: rows move when the core
 * answers; every write also refreshes the stage rail and the controls.
 */
import { createQuery, createMutation, useQueryClient } from '@tanstack/svelte-query';
import { getThemes, getTheme, getSubjectThemes, postThemeVerb, postTheme, postFindRelated, putThemeCategory, deleteThemeCategory, putThemeMember, deleteThemeMember,
  getThemeCategories, getRadar, postRadarVerb, getReviewSettings, postRunReview, postThesisVerdict, getThemeUpside, postUpsideResearch, type ThemeVerb, type Market, type Role } from './api';

export const themesKey = () => ['themes', 'list'] as const;
export const themeKey = (id: string) => ['themes', id] as const;
export const subjectThemesKey = (id: string) => ['themes', 'subject', id] as const;
export const radarKey = () => ['themes', 'radar'] as const;
export const reviewSettingsKey = () => ['themes', 'review', 'settings'] as const;

export const useThemes = () => createQuery(() => ({ queryKey: themesKey(), queryFn: getThemes, staleTime: 5000, refetchInterval: 60_000 }));
export const useTheme = (id: () => string) => createQuery(() => ({ queryKey: themeKey(id()), queryFn: () => getTheme(id()), staleTime: 5000, enabled: !!id(), refetchInterval: 60_000 }));
export const useSubjectThemes = (id: () => string) => createQuery(() => ({ queryKey: subjectThemesKey(id()), queryFn: () => getSubjectThemes(id()), staleTime: 60_000, enabled: !!id() }));

const refresh = (qc: ReturnType<typeof useQueryClient>) => { for (const k of [['themes'], ['stages'], ['controls'], ['signoff']]) qc.invalidateQueries({ queryKey: k }); };

export const useThemeVerb = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: ({ id, verb, note }: { id: string; verb: ThemeVerb; note?: string }) => postThemeVerb(id, verb, note),
    onSettled: () => refresh(qc),
  }));
};
export const useNameTheme = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: ({ name, coins, market }: { name: string; coins: string[]; market?: Market }) => postTheme(name, coins, undefined, market),
    onSettled: () => refresh(qc),
  }));
};

/** The category list for the add box: only asked once the operator types. */
export const useCategorySearch = (q: () => string) => createQuery(() => ({ queryKey: ['themes', 'categories', q()], queryFn: () => getThemeCategories(q()), enabled: q().trim().length >= 2, staleTime: 300_000 }));

/** One mutation for the theme page's controls over its coins and categories; every one refreshes the page when the core answers. */
export type PeerEdit =
  | { kind: 'find'; id: string }
  | { kind: 'add_category' | 'remove_category'; id: string; category: string }
  | { kind: 'set_member'; id: string; coin: string; role: Role }
  | { kind: 'remove_member'; id: string; coin: string };
export const usePeerEdit = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: (e: PeerEdit): Promise<unknown> => {
      switch (e.kind) {
        case 'find': return postFindRelated(e.id);
        case 'add_category': return putThemeCategory(e.id, e.category);
        case 'remove_category': return deleteThemeCategory(e.id, e.category);
        case 'set_member': return putThemeMember(e.id, e.coin, e.role);
        case 'remove_member': return deleteThemeMember(e.id, e.coin);
      }
    },
    onSettled: () => refresh(qc),
  }));
};

/** The trend radar: now and next, newest day per market. */
export const useRadar = () => createQuery(() => ({ queryKey: radarKey(), queryFn: getRadar, staleTime: 30_000, refetchInterval: 120_000 }));
export const useRadarVerb = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: ({ market, key, verb }: { market: Market; key: string; verb: 'draft' | 'dismiss' }) => postRadarVerb(market, key, verb),
    onSettled: () => refresh(qc),
  }));
};
/** The daily review's settings card and its Run now. */
export const useReviewSettings = () => createQuery(() => ({ queryKey: reviewSettingsKey(), queryFn: getReviewSettings, staleTime: 30_000 }));
export const useRunReview = () => {
  const qc = useQueryClient();
  return createMutation(() => ({ mutationFn: () => postRunReview(), onSettled: () => refresh(qc) }));
};
/** Accept or reject a proposed thesis version on a theme's page. */
export const useThesisVerdict = () => {
  const qc = useQueryClient();
  return createMutation(() => ({ mutationFn: ({ id, verdict }: { id: string; verdict: 'accept' | 'reject' }) => postThesisVerdict(id, verdict), onSettled: () => refresh(qc) }));
};

/** The theme's best upside now (once a day; refetched with the page). */
export const upsideKey = (id: string) => ['themes', id, 'upside'] as const;
export const useThemeUpside = (id: () => string) => createQuery(() => ({ queryKey: upsideKey(id()), queryFn: () => getThemeUpside(id()), staleTime: 60_000, enabled: !!id() }));
/** Research this on a pick: the operator's own deep dive (deduplicated in the core). */
export const useUpsideResearch = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: ({ id, subjectId }: { id: string; subjectId: string }) => postUpsideResearch(id, subjectId),
    onSettled: () => { qc.invalidateQueries({ queryKey: ['queue'] }); qc.invalidateQueries({ queryKey: ['stages'] }); },
  }));
};

