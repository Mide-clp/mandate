/**
 * Runtime favicon (headers skill): a data: SVG regenerated from the current theme's resolved
 * tokens on every state change and on every data-theme change. No prefers-color-scheme inside.
 */
import tokens from './tokens.json';

type Variant = { kind: 'idle' } | { kind: 'running' } | { kind: 'paused' } | { kind: 'needs'; count: number };
const colours = (theme: 'paper' | 'night') => {
  const t = (tokens as Record<string, { favicon: Record<string, string>; solid: { danger: { contrast: string } } }>)[theme];
  return { paper: t.favicon.paper, ink: t.favicon.ink, accent: t.favicon.accent, danger: t.favicon.danger, numeral: t.solid.danger.contrast };
};
const mark = (ink: string) => `<g stroke="${ink}" stroke-width="3" stroke-linecap="round"><line x1="16" y1="5" x2="16" y2="27"/><line x1="5" y1="16" x2="27" y2="16"/><line x1="8.2" y1="8.2" x2="23.8" y2="23.8"/><line x1="23.8" y1="8.2" x2="8.2" y2="23.8"/></g>`;

export function faviconSvg(v: Variant, theme: 'paper' | 'night'): string {
  const c = colours(theme);
  let body: string;
  if (v.kind === 'needs') {
    const text = v.count > 9 ? '9+' : String(v.count);
    body = `<circle cx="16" cy="16" r="15" fill="${c.danger}"/><text x="16" y="16" text-anchor="middle" dominant-baseline="central" font-family="system-ui, sans-serif" font-weight="500" font-size="${text.length > 1 ? 15 : 18}" fill="${c.numeral}">${text}</text>`;
  } else {
    body = `<rect x="0" y="0" width="32" height="32" rx="6" fill="${c.paper}"/>`;
    if (v.kind === 'paused') body += `<rect x="7" y="6" width="6" height="20" rx="1" fill="${c.ink}"/><rect x="19" y="6" width="6" height="20" rx="1" fill="${c.ink}"/>`;
    else { body += mark(c.ink); if (v.kind === 'running') body += `<circle cx="25" cy="25" r="5" fill="${c.accent}" stroke="${c.paper}" stroke-width="1.5"/>`; }
  }
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32">${body}</svg>`;
}

export function setFavicon(v: Variant) {
  if (typeof document === 'undefined') return;
  const theme = document.documentElement.dataset.theme === 'night' ? 'night' : 'paper';
  let link = document.querySelector<HTMLLinkElement>('link[rel="icon"]');
  if (!link) { link = document.createElement('link'); link.rel = 'icon'; document.head.appendChild(link); }
  link.type = 'image/svg+xml';
  link.href = `data:image/svg+xml,${encodeURIComponent(faviconSvg(v, theme))}`;
}
