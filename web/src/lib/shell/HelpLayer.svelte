<!-- Help marks, once for the whole app (the prototype's m.js help layer). It finds column headers, section and card
     headings, chart text, status badges and labelled figures whose text has a sentence in the copy file (words.ts
     `help`), and gives each a mark: headings and headers get a small "?" button after their text; badges and chart
     text become their own dotted trigger. The tip opens on hover and keyboard focus, on tap on a phone, and closes on
     Escape, a tap or click outside, or scroll. It is placed beside the label, never over the data it explains. The
     trigger is a button with an accessible name and aria-describedby pointing at the tip (role tooltip). No sentence
     lives here. window.__help.candidates() lists every label it considered, for the missing-copy audit. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { help, helpPage, type HelpItem } from '$lib/words';

  const HSEL: [string, string][] = [
    ['column', 'th, [role="columnheader"], .pr.ph > span'],
    ['heading', '.bar > span:first-child, .stage-body h2, .below h2, .why-h h2, .memo-h h3, .lab, .grp, .fx-k > span, dt, .sigs-h > b, .spend .of, .rt-h'],
    ['badge', '.stampmark, .st-w > span > b'],
    ['chart', 'svg text']
  ];
  const pageKey = $derived(helpPage(page.route.id));
  let tipText = $state('');
  let tipTerm = $state<string | null>(null);
  let open = $state(false);
  let tipEl: HTMLDivElement;
  let tipFor: HTMLElement | null = null;
  let hideT = 0, showT = 0;

  const norm = (t: string | null) => (t ?? '').replace(/\s+/g, ' ').trim();
  const slug = (s: string) => s.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '');
  const helpFor = (text: string): HelpItem | null => help.pages[pageKey]?.[text] ?? help.common[text] ?? null;
  const textOf = (el: Element) => norm(Array.from(el.childNodes).filter((n) => !(n instanceof Element && n.classList.contains('hm'))).map((n) => n.textContent).join(' '));

  function candidates() {
    const out: { kind: string; text: string; has: boolean; el: Element }[] = [];
    for (const [kind, sel] of HSEL)
      document.querySelectorAll(sel).forEach((el) => {
        const r = el.getBoundingClientRect();
        if (!r.width || el.closest('.top, .nav, .tabbar, .helptip, [data-nohelp]')) return;
        const t = textOf(el);
        if (!t || t.length > 48 || /^[\d$.,%:+\-–x ]+$/.test(t)) return;
        out.push({ kind, text: t, has: !!helpFor(t), el });
      });
    return out;
  }
  function place(trigger: Element, kind: string) {
    const r = trigger.getBoundingClientRect(), w = tipEl.offsetWidth, hh = tipEl.offsetHeight, gap = 8, top0 = 64;
    let order = ['above', 'right', 'left', 'below'];
    if (kind === 'chart' && trigger instanceof SVGElement) {
      const s = trigger.ownerSVGElement?.getBoundingClientRect();
      if (s && r.top > s.top + s.height / 2) order = ['below', 'right', 'left', 'above'];
    }
    const pos: Record<string, [number, number]> = { above: [r.left + r.width / 2 - w / 2, r.top - hh - gap], below: [r.left + r.width / 2 - w / 2, r.bottom + gap], right: [r.right + gap, r.top + r.height / 2 - hh / 2], left: [r.left - w - gap, r.top + r.height / 2 - hh / 2] };
    const fits = ([x, y]: [number, number]) => x >= 8 && y >= top0 && x + w <= innerWidth - 8 && y + hh <= innerHeight - 8;
    const side = order.find((o) => fits(pos[o])) ?? order[0];
    let [x, y] = pos[side];
    x = Math.max(8, Math.min(innerWidth - w - 8, x));
    y = Math.max(8, Math.min(innerHeight - hh - 8, y));
    tipEl.style.left = Math.round(x) + 'px';
    tipEl.style.top = Math.round(y) + 'px';
  }
  function show(t: HTMLElement) {
    clearTimeout(hideT);
    clearTimeout(showT);
    const item = helpFor(t.dataset.helpText ?? '');
    if (!item) return;
    tipText = typeof item === 'string' ? item : item.say;
    tipTerm = typeof item === 'string' ? null : (item.term ?? null);
    if (tipFor && tipFor !== t) unmark(tipFor);
    tipFor = t;
    t.setAttribute('aria-describedby', 'helptip');
    t.setAttribute('aria-expanded', 'true');
    open = true;
    requestAnimationFrame(() => place(t, t.dataset.helpKind ?? ''));
  }
  function unmark(t: HTMLElement) {
    t.removeAttribute('aria-describedby');
    t.setAttribute('aria-expanded', 'false');
  }
  function hide(ms = 0) {
    clearTimeout(showT);
    clearTimeout(hideT);
    hideT = window.setTimeout(() => {
      open = false;
      if (tipFor) unmark(tipFor);
      tipFor = null;
    }, ms);
  }
  function wire(t: HTMLElement) {
    t.addEventListener('pointerenter', (e) => { if (e.pointerType === 'mouse') { clearTimeout(hideT); showT = window.setTimeout(() => show(t), 120); } });
    t.addEventListener('pointerleave', (e) => { if (e.pointerType === 'mouse') { clearTimeout(showT); hide(150); } });
    t.addEventListener('focus', () => show(t));
    t.addEventListener('blur', () => setTimeout(() => { if (!tipEl.contains(document.activeElement)) hide(0); }));
    t.addEventListener('click', (e) => {
      const touch = !!(e as PointerEvent).pointerType && (e as PointerEvent).pointerType !== 'mouse';
      if (t.classList.contains('hm') || touch) { e.stopPropagation(); e.preventDefault(); }
      if (touch && tipFor === t && open) hide(0);
      else show(t);
    });
    t.addEventListener('keydown', (e) => {
      if (e.key === 'Escape' && tipFor === t) { e.stopPropagation(); hide(0); }
      if ((e.key === 'Enter' || e.key === ' ') && t.tagName !== 'BUTTON') { e.preventDefault(); e.stopPropagation(); show(t); }
      if (e.key === 'Tab' && !e.shiftKey && tipFor === t && tipTerm) { e.preventDefault(); tipEl.querySelector<HTMLElement>('a')?.focus(); }
    });
  }
  function attach() {
    for (const { kind, text, has, el } of candidates()) {
      const h = el as HTMLElement;
      if (!has || h.dataset.hk) continue;
      h.dataset.hk = '1';
      const about = `${help.ui.about} ${text}`;
      const inside = el.closest('button, a, summary, [role="button"], label');
      if (kind === 'badge' || kind === 'chart' || (inside && kind !== 'column')) {
        if (inside && kind !== 'badge' && kind !== 'chart') continue; // never a trigger inside another control
        el.classList.add(kind === 'chart' ? 'help-t' : 'has-help');
        el.setAttribute('tabindex', '0');
        el.setAttribute('role', 'button');
        el.setAttribute('aria-label', kind === 'badge' ? `${text}. ${about}` : about);
        h.dataset.helpText = text;
        h.dataset.helpKind = kind;
        wire(h);
        continue;
      }
      const b = document.createElement('button');
      b.type = 'button';
      b.className = 'hm';
      b.setAttribute('aria-label', about);
      b.setAttribute('aria-expanded', 'false');
      b.dataset.helpText = text;
      b.dataset.helpKind = kind;
      b.innerHTML = '<span aria-hidden="true">?</span>';
      // a sortable header's text sits in its own button; the mark goes beside that button, not inside it
      if (inside && kind === 'column') inside.after(b);
      else el.append(b);
      wire(b);
    }
  }
  onMount(() => {
    let q = 0;
    const scan = () => { if (!q) q = requestAnimationFrame(() => { q = 0; attach(); }); };
    const mo = new MutationObserver((ms) => { if (ms.some((m) => !(m.target instanceof Element && m.target.closest('.helptip')))) scan(); });
    mo.observe(document.documentElement, { childList: true, subtree: true });
    const down = (e: PointerEvent) => { if (open && !tipEl.contains(e.target as Node) && !(tipFor && tipFor.contains(e.target as Node))) hide(0); };
    const key = (e: KeyboardEvent) => { if (e.key === 'Escape' && open) { const t = tipFor; hide(0); if (t && tipEl.contains(document.activeElement)) t.focus(); } };
    const away = () => open && hide(0);
    document.addEventListener('pointerdown', down, true);
    document.addEventListener('keydown', key);
    addEventListener('scroll', away, { passive: true, capture: true });
    addEventListener('resize', away);
    (window as unknown as { __help: unknown }).__help = { candidates: () => candidates().map(({ kind, text, has }) => ({ kind, text, has })), page: () => pageKey };
    scan();
    return () => { mo.disconnect(); document.removeEventListener('pointerdown', down, true); document.removeEventListener('keydown', key); removeEventListener('scroll', away, { capture: true }); removeEventListener('resize', away); };
  });
  function term(e: MouseEvent, href: string) {
    e.preventDefault();
    hide(0);
    goto(href);
  }
  function tipKey(e: KeyboardEvent) {
    if (e.key === 'Escape' || e.key === 'Tab') { e.preventDefault(); const t = tipFor; hide(0); t?.focus(); }
  }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="helptip" class:on={open} id="helptip" role="tooltip" hidden={!open} bind:this={tipEl} onpointerenter={() => clearTimeout(hideT)} onpointerleave={(e) => e.pointerType === 'mouse' && hide(150)}>
  <p>{tipText}</p>
  {#if tipTerm}<a class="hl" href="/guide#w-{slug(tipTerm)}" onclick={(e) => term(e, `/guide#w-${slug(tipTerm ?? '')}`)} onkeydown={tipKey}>{help.ui.glossary} {tipTerm}</a>{/if}
</div>
