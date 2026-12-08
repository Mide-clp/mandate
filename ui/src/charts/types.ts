/** Plain row shapes that the shared charts read. Each app maps its API into them. */

/** One wire line. Server sentences and live stream rows use it. */
export type WireRow = {
  key: string; at: string; sentence: string; actor?: string; verb?: string; error?: boolean; detail?: string;
  cost?: string; duration?: string; burst?: number; rows?: { at: string; sentence: string }[]; end?: string;
  unread?: boolean; live?: boolean; arrived?: number;
};

/** One step of a session terminal (SessionTerminal). */
export type SessionLine = { key: string; at: string; kind: 'start' | 'tool' | 'end'; verb: string; arg: string; tone?: 'ok' | 'bad' };

/** One line of a transcript terminal (Terminal). kinds set the line colour. detail makes it a selectable step. */
export type TermLine = { key: string; kind: 'cmd' | 'out' | 'ok' | 'warn' | 'err' | 'dim'; text: string; detail?: string; at?: string };
