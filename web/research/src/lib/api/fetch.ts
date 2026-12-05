/**
 * The one fetch over the Go core; orval's mutator and the hand-typed client share it. Reads are open. Writes ride the
 * browser's sign-in: an HttpOnly session cookie the core set at POST /api/session, sent same-origin like any cookie
 * (the page never sees it and no bearer token is sent from the browser). Before the first write, when GET
 * /api/session says this browser is signed out, and on any 401, the sign-in dialog opens; once signed in the write is
 * sent (again) automatically. Not now leaves it unsent with a toast.
 */
import { toast } from 'svelte-sonner';
import { ApiError } from './error';
import { session } from './session.svelte';
import { who } from '#lib/mandate/me.svelte';

export { ApiError };

/** Signals the shell that a response landed (freshness line); set by the layout. */
export let onResponse: ((at: string) => void) | null = null;
export function setResponseListener(f: ((at: string) => void) | null) { onResponse = f; }

export const NOT_SIGNED_IN = 'Not signed in: nothing was changed.';

function notSignedIn(): ApiError {
  toast(NOT_SIGNED_IN, { id: 'not-signed-in' });
  return new ApiError(401, NOT_SIGNED_IN, true);
}

export async function apiFetch<T>(path: string, init: { method?: string; body?: unknown; headers?: Record<string, string>; signal?: AbortSignal } = {}): Promise<T> {
  const method = init.method ?? 'GET';
  const write = method !== 'GET' && method !== 'HEAD';
  const headers: Record<string, string> = { ...(init.headers ?? {}) };
  if (init.body !== undefined) headers['Content-Type'] = 'application/json';
  if (!write && typeof window !== 'undefined') {
    const m = /^\/api\/(subjects|bundles|runs|evidence|reports)(\?(.*))?$/.exec(path);
    if (m && !/(^|&)(subject_id|bundle_id|run_id|report_id|wallet)=/.test(m[3] ?? '')) {
      who.start();
      await who.ready;
      if (!who.admin) {
        if (!who.view || (m[1] !== 'subjects' && m[1] !== 'bundles')) return [] as T;
        path = `/api/${m[1]}?wallet=${encodeURIComponent(who.view)}${m[3] ? `&${m[3]}` : ''}`;
      }
    }
  }
  const url = path.startsWith('/api/') ? `/api/research/${path.slice(5)}` : path === '/healthz' ? '/api/research/healthz' : path;
  const send = () => fetch(url, { method, headers, credentials: 'same-origin', body: init.body === undefined ? undefined : JSON.stringify(init.body), signal: init.signal });

  if (write) {
    if (!session.known) await session.refresh();
    if (session.known && !session.signedIn && !(await session.requestSignIn())) throw notSignedIn();
  }
  let r = await send();
  if (write && r.status === 401) {
    session.lost();
    if (!(await session.requestSignIn())) throw notSignedIn();
    r = await send();
  }
  if (!r.ok) { let msg = r.statusText; try { msg = (await r.json()).error ?? msg; } catch { /* keep */ } throw new ApiError(r.status, msg); }
  onResponse?.(r.headers.get('date') ?? new Date().toISOString());
  if (r.status === 204) return undefined as T;
  return (await r.json()) as T;
}
