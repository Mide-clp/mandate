// The core's JSON API, same origin. Team data is always read through /api/t/{team}/..., which the core scopes to
// that team (a member who is not in it gets 404). Errors carry the server's own sentence for the page to show.

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    public sentence: string,
    /** On a refusal for too many reads: true when it lasts until 00:00 UTC, false for the per-minute rate. */
    public daily: boolean = false,
    /** The refusal's whole answer, for the few that carry more than a sentence (a check-up refusal's latest). */
    public body: Record<string, unknown> = {}
  ) {
    super(sentence || code || `HTTP ${status}`);
  }
}

export async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  if (init.body && !headers.has('Content-Type')) headers.set('Content-Type', 'application/json');
  headers.set('Accept', 'application/json');
  let res: Response;
  const reading = !init.method || init.method === 'GET';
  for (let tries = 0; ; tries++) {
    try {
      res = await fetch(path, { credentials: 'same-origin', ...init, headers });
    } catch {
      throw new ApiError(0, 'offline', 'Mandate could not be reached. Check your connection and try again.');
    }
    // Too many reads in one minute passes in seconds: a read waits as long as the core says and asks again, twice at
    // most, so the page opens instead of stopping. A refusal for the day, or a longer wait, is given to the page.
    const wait = Number(res.headers.get('Retry-After'));
    if (res.status !== 429 || !reading || tries >= 2 || !(wait > 0 && wait <= 8)) break;
    if ((await res.clone().json().catch(() => null))?.daily === true) break;
    await new Promise((r) => setTimeout(r, wait * 1000));
  }
  const text = await res.text();
  let body: unknown = null;
  try {
    body = text ? JSON.parse(text) : null;
  } catch {
    body = null;
  }
  if (!res.ok) {
    const b = (body ?? {}) as { error?: string; sentence?: string; daily?: boolean };
    // Only the core's own sentence is ever printed; any other error body gets the plain line.
    const sentence = b.sentence || 'Mandate could not do that just now. Nothing was changed. Try again.';
    throw new ApiError(res.status, b.sentence ? b.error || '' : '', sentence, b.daily === true, b);
  }
  return body as T;
}

/** The path of a team route: teamPath(1, 'policy') is /api/t/1/policy. */
export const teamPath = (team: number | string, rest: string) => `/api/t/${team}/${rest.replace(/^\//, '')}`;

export const send = (method: string, body?: unknown): RequestInit => ({ method, body: body === undefined ? undefined : JSON.stringify(body) });

/** True when the core refused a read because this visitor has used the day's reads. The core's own sentence for
 *  that is never printed: each page says what the person can do after 00:00 UTC in its own words. */
export const dayUsed = (e: unknown): boolean => e instanceof ApiError && e.status === 429 && e.daily;
