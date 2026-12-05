/** Shapes the detail components share (kept in a .ts file so plain modules can import them). */
import type { Stance } from './copy';
export type ClaimRow = { k: number; stance: Stance; claim: string; component: string | null; reliability: string | null; weight: number; url: string | null; excerpt: string | null };
export type Side = { text: string; source: string };
export type Topic = { title: string; found: Side; against: Side };
export type StepState = 'queued' | 'running' | 'done' | 'failed' | 'skipped';
export type Step = { role: string; label: string; state: StepState; word: string; line: string; href?: string; group: 'research' | 'advocate' | 'review' };
export type TermLine = { key: string; kind: 'cmd' | 'out' | 'ok' | 'warn' | 'err' | 'dim'; text: string; detail?: string; at?: string };
