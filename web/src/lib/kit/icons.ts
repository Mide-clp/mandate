// The line glyphs, drawn on a 16 px grid with a 1.6 px stroke.
export const PATHS = {
  search: '<circle cx="7" cy="7" r="4.5"/><path d="M10.5 10.5L14 14"/>',
  right: '<path d="M3 8h10M9 4l4 4-4 4"/>',
  check: '<path d="M3 8.5l3.2 3.2L13 5"/>',
  warn: '<path d="M8 2.5l6 10.5H2z"/><path d="M8 7v2.6M8 11.6v.1"/>',
  cross: '<path d="M4 4l8 8M12 4l-8 8"/>',
  dash: '<path d="M4 8h8"/>',
  moon: '<path d="M13 9.5A5.5 5.5 0 016.5 3 5.5 5.5 0 1013 9.5z"/>',
  sun: '<circle cx="8" cy="8" r="3"/><path d="M8 1.5v1.5M8 13v1.5M1.5 8H3M13 8h1.5M3.4 3.4l1 1M11.6 11.6l1 1M3.4 12.6l1-1M11.6 4.4l1-1"/>',
  out: '<path d="M6 3H3v10h10v-3M9 3h4v4M13 3L7.5 8.5"/>',
  pen: '<path d="M3 13l.6-2.6L10.5 3.5l2 2-6.9 6.9z"/>',
  down: '<path d="M4 6l4 4 4-4"/>',
  plus: '<path d="M8 3v10M3 8h10"/>',
  left: '<path d="M13 8H3M7 4L3 8l4 4"/>',
  list: '<path d="M3 4h10M3 8h10M3 12h10"/>',
  pulse: '<path d="M1.5 8h3l1.5-4 3 8 1.5-4h4"/>',
  book: '<path d="M3 3h4a1.5 1.5 0 011.5 1.5V13a1.5 1.5 0 00-1.5-1.5H3zM13 3H9.5A1.5 1.5 0 008 4.5"/><path d="M8 13a1.5 1.5 0 011.5-1.5H13V3"/>',
  more: '<circle cx="3.5" cy="8" r="0.6"/><circle cx="8" cy="8" r="0.6"/><circle cx="12.5" cy="8" r="0.6"/>',
  clock: '<circle cx="8" cy="8" r="5.5"/><path d="M8 5v3l2 1.5"/>',
  wallet: '<path d="M2.5 5h10a1 1 0 011 1v6a1 1 0 01-1 1h-9a1 1 0 01-1-1zM2.5 5V4a1 1 0 011-1h7"/><path d="M11 9h.1"/>',
  people: '<circle cx="6" cy="6" r="2.2"/><path d="M2 13c.4-2.2 2-3.3 4-3.300s3.600 1.100 4 3.300"/><path d="M10.500 4a2.200 2.200 0 010 4.200M11.800 9.900c1.200.4 2 1.500 2.200 3.100"/>',
  ask: '<path d="M2.500 3.500h11v7.500H7l-3 2.500V11H2.500z"/>'
} as const;
export type IconName = keyof typeof PATHS;

export type St = 'holds' | 'out' | 'broken' | 'unknown' | 'w';
/** Each state has its own shape, so it reads without colour. */
export const GLYPH: Record<St, IconName> = { holds: 'check', out: 'warn', broken: 'cross', unknown: 'dash', w: 'pen' };
export const WORD: Record<St, string> = { holds: 'Within limit', out: 'Outside its limit', broken: 'Broken', unknown: 'Could not check', w: 'Note written' };
