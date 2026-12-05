/**
 * The subject contract of the shared 3D medallion (platform/ui, decision D23; spec 3.2). A console maps its own data
 * to it: the research console a researched asset with its claims, Meme Desk a token with its sources and signals.
 * weight is 0 to 1 (bead size); stance colours the bead (for in success, against in danger, neutral muted); label is
 * the bead's tooltip and screen reader line.
 */
import type { Inscription } from './face';

export type SpecimenStance = 'for' | 'against' | 'neutral';
export type SpecimenNode = { id: string; weight: number; stance: SpecimenStance; label: string; source?: string };
export type SpecimenSubject = {
  id: string;
  name: string;
  symbol: string;
  /** 0 to 360; defaults to a stable hue from the name. */
  hue?: number;
  /** Out of 100, a printed figure, or null. */
  score?: number | string | null;
  /** A short state word struck into the ring (Watching, Open position). */
  stage?: string;
  inscription?: Inscription;
  nodes: SpecimenNode[];
};
