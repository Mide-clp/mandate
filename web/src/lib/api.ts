// The core's JSON API, on the same origin. Team data always comes through /api/t/{team}/...
// The core limits each such route to its team. A wallet that is not a member gets 404.
// Errors carry the server's own sentence, and the page shows it.

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    public sentence: string,
    /** On a refusal for too many reads: true when it lasts until 00:00 UTC, false for the per-minute rate. */
    public daily: boolean = false,
    /** The whole answer of a refusal. A few refusals carry more than a sentence, such as the latest check-up. */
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
      // A read tries once more after a second, as the core may be restarting. A write never repeats by itself.
      if (reading && tries === 0) {
        await new Promise((r) => setTimeout(r, 1000));
        continue;
      }
      throw new ApiError(0, 'offline', 'Mandate could not be reached. Check your connection and try again.');
    }
    // A per-minute refusal ends in seconds. The read waits as long as the core says, then tries again, at most twice.
    // Thus the page opens and does not stop. The page gets a refusal for the day or a longer wait.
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
    // The page prints only the core's own sentence. Any other error body gets the plain line.
    const sentence = b.sentence || 'Mandate could not do that just now. Nothing was changed. Try again.';
    throw new ApiError(res.status, b.sentence ? b.error || '' : '', sentence, b.daily === true, b);
  }
  return body as T;
}

/** teamPath(1, 'policy') is /api/t/1/policy. */
export const teamPath = (team: number | string, rest: string) => `/api/t/${team}/${rest.replace(/^\//, '')}`;

export const send = (method: string, body?: unknown): RequestInit => ({ method, body: body === undefined ? undefined : JSON.stringify(body) });

/** True when the core refused a read because this visitor used all the reads for the day.
 *  The page does not print the core's sentence for this. Each page says in its own words what to do after 00:00 UTC. */
export const dayUsed = (e: unknown): boolean => e instanceof ApiError && e.status === 429 && e.daily;
