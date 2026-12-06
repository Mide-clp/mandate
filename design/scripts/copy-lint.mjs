#!/usr/bin/env node
// copy-lint: the plain-words check for an app's user-facing words (the three apps' shared voice rules).
//
//   node platform/design/scripts/copy-lint.mjs [options] <dir or file>...     (default: web/src)
//   make copy-lint                       (with `include platform/copy-lint.mk` in the app's Makefile)
//
// Reads .svelte (template text, words in attributes such as title, label and aria-label, strings in script
// and in {expressions}), .ts and .js (string literals: copy files, help keys) and, when named, .go (string
// literals, minus logs, SQL and wrapped errors). Tests, generated folders and node_modules are skipped.
//
// Reports, as file:line:
//   banned  a word on the banned list, with what to write instead      (fails the run)
//   long    a sentence over 25 words (--max-words to change)           (fails the run)
//   check   a word that is banned only in some senses ("followed", "figure", "reading"); read it once
// Options: --max-words N, --allow word,word (drop rules by word), --warn (report, never fail), --json.
// Silence one line: put `copy-lint-ignore` in a comment on that line or the line above (say why).
// Silence a file: `copy-lint-ignore-file` anywhere in it.

import { readFileSync, readdirSync, statSync, existsSync, realpathSync } from 'node:fs';
import { join, relative, extname } from 'node:path';
import { pathToFileURL } from 'node:url';

// The banned list, from the apps' shared voice rules ("Banned words, all three apps"). `words` names the rule for
// --allow and the report; `write` is the voice file's replacement.
export const RULES = [
  { words: 'closed trade', re: /\bclosed trades?\b/i, write: 'tokens you bought and sold; "sold in full"' },
  { words: 'round trip', re: /\bround[ -]trips?\b/i, write: 'tokens you bought and sold' },
  { words: 'position', re: /\bpositions?\b/i, write: 'tokens you bought and sold; still holding' },
  { words: 'this period', re: /\b(?:in )?this (?:period|month)\b/i, write: 'the dates: "from 3 Nov to 3 Dec"' },
  { words: 'priced', re: /\b(?:priced|measured|could measure)\b/i, write: 'checked' },
  { words: 'before costs', re: /\b(?:before|after) costs\b/i, write: 'name the thing: "fees, tips and price moves"' },
  { words: 'filed', re: /\b(?:filing|filed)\b/i, write: 'propose, proposed; "wrote down" for a note' },
  { words: 'fill', re: /\bfills?\b(?!\s+(?:in|up|out)\b)/i, write: 'trade' },
  { words: 'route', re: /\broutes?\b/i, write: 'pool, pools' },
  { words: 'benchmark', re: /\b(?:benchmarks?|arrival price)\b/i, write: 'fair price: "what other people got in the same pool just before you"' },
  { words: 'realized', re: /\b(?:un)?reali[sz]ed\b/i, write: 'made or lost on what you sold; still holding' },
  { words: 'cohort', re: /\b(?:cohorts?|vintages?)\b/i, write: 'tokens launched that week' },
  { words: 'sample size', re: /\bsample sizes?\b|(?<![\w.])n\s*=\s*\d/i, write: '"based on 764 tokens"' },
  { words: 'median', re: /\bmedians?\b|\ba trade in the middle\b/i, write: 'typical' },
  { words: 'not added up', re: /\b(?:could )?not (?:be )?added up\b/i, write: '"Tare could not work this out"' },
  { words: 'born', re: /\bborn\b/i, write: 'launched' },
  { words: 'record id', re: /\brecord ids?\b/i, write: 'nothing: say what the person can do instead' },
  { words: 'endpoint', re: /\bendpoints?\b/i, write: 'nothing: say what the person can do instead' },
  { words: 'job', re: /\bjobs?\b/i, write: 'nothing: say what the person can do instead' },
  { words: 'API', re: /(?<!CoinGecko )\bAPI\b/, write: 'nothing ("Powered by CoinGecko API" stays)' },
  // CoinGecko's attribution guide: only its own forms, and no claim of endorsement.
  { words: 'Data by CoinGecko', re: /(?<!\bprice )\bdata by (?:coingecko|geckoterminal)\b/i, write: '"Data provided by CoinGecko", "Price data by CoinGecko", "Source: CoinGecko" or "Powered by CoinGecko API" (on-chain data: "On-chain data provided by GeckoTerminal"); use the Attribution component' },
  { words: 'CoinGecko endorsement', re: /\b(?:official(?: data)? partner|partner(?:s|ed|ship)?(?: with| of)?|in collaboration with|in partnership with|recommended by|endorsed by|together with)\b[^.!?\n]{0,24}\b(?:coingecko|geckoterminal)\b|\b(?:coingecko|geckoterminal)\b[^.!?\n]{0,24}\b(?:partner(?:s|ship)?|endorse[sd]?|recommends?)\b/i, write: 'nothing: credit the data ("Data provided by CoinGecko") and claim no partnership or endorsement' },
  { words: 'fetch', re: /\bfetch(?:es|ed|ing)?\b/i, write: 'nothing: say what is happening' },
  { words: 'null', re: /\bnull\b/i, write: 'nothing: say what is missing and why' },
  { words: 'bucket', re: /\bbuckets?\b/i, write: 'nothing: name the group' },
  { words: 'replay', re: /\breplay(?:s|ed|ing)?\b/i, write: 'nothing: every app shows live data only' },
  { words: 'instance', re: /\binstances?\b/i, write: 'nothing: name the thing' },
  // Banned in one sense only: reported to read, never failing the run.
  { words: 'followed', re: /\bfollowed\b/i, write: 'checked (when the app is doing it)', level: 'check' },
  { words: 'figure', re: /\bfigures?\b/i, write: 'number (to the reader)', level: 'check' },
  { words: 'reading', re: /\b(?:a|the|this|that|each|every|last|latest|first|its|one|no|new)\s+reading\b|\breadings\b/i, write: 'number, estimate, check (of a number)', level: 'check' },
];

const FUNCTION_WORDS = new Set('the a an to of in on is are was were be you your yours this that these those it its for and or not no with by from at as if then than when what which who how we our they their there here can will would could should has have had do does did all each every more less one two'.split(' '));
const PROSE_ATTRS = new Set(['title', 'aria-label', 'aria-description', 'aria-roledescription', 'placeholder', 'alt', 'label', 'text', 'words', 'sub', 'note', 'help', 'caption', 'empty', 'none', 'what', 'sentence', 'description', 'heading', 'hint', 'message', 'tip', 'summary', 'foot', 'meta', 'unit', 'noun', 'one', 'after', 'verb', 'notyet', 'lede', 'kicker', 'body', 'detail', 'confirm', 'cancel', 'error']);
const CODE_ATTRS = /^(class|style|href|src|srcset|id|for|type|name|role|rel|target|method|action|lang|dir|tabindex|width|height|viewbox|d|fill|stroke|points|transform|xmlns|x|y|r|cx|cy|rx|ry|offset|stop-color|data-.*|on.*|bind:.*|use:.*|transition:.*|in:.*|out:.*|animate:.*|class:.*|style:.*|let:.*|aria-(hidden|controls|labelledby|describedby|current|expanded|selected|checked|pressed|live|haspopup|owns|modal|level|valuenow|valuemin|valuemax|orientation)|variant|tone|size|kind|icon|glyph|key|slot|mode|state|status|align|side|placement|as|autocomplete|inputmode|pattern|enterkeyhint|loading|decoding|fetchpriority|crossorigin|integrity|sizes|media|content|charset|http-equiv)$/i;
const INLINE_TAGS = new Set(['b', 'i', 'em', 'strong', 'span', 'a', 'code', 'abbr', 'time', 'small', 'mark', 'sub', 'sup', 'kbd', 'q', 'u', 's', 'bdi', 'wbr', 'br']);

// ---- text pieces with their source offsets ------------------------------------------------------------

// A piece is { text, at: number[] } where at[i] is the source offset of text[i]; placeholders map to the
// offset where they stood.
const piece = () => ({ text: '', at: [] });
const push = (p, s, from) => { for (let i = 0; i < s.length; i++) { p.text += s[i]; p.at.push(from + i); } };

// String literals in TS, JS or Go source between [start, end). `${...}` in template literals and `{...}`
// are replaced by "N" (one word). Comments are skipped.
function literals(src, start, end, lang) {
  const out = [];
  let i = start;
  while (i < end) {
    const c = src[i], d = src[i + 1];
    if (c === '/' && d === '/') { while (i < end && src[i] !== '\n') i++; continue; }
    if (c === '/' && d === '*') { const j = src.indexOf('*/', i + 2); i = j < 0 ? end : j + 2; continue; }
    if (c === '"' || c === '`' || (c === "'" && lang !== 'go')) {
      const p = piece();
      const from = i;
      i++;
      while (i < end && src[i] !== c) {
        if (src[i] === '\\' && !(lang === 'go' && c === '`')) {
          const e = src[i + 1];
          push(p, e === 'n' || e === 't' ? ' ' : e === 'u' || e === 'x' ? '' : e, i);
          i += 2;
          continue;
        }
        if (c === '`' && lang !== 'go' && src[i] === '$' && src[i + 1] === '{') {
          let depth = 1, j = i + 2;
          while (j < end && depth) { if (src[j] === '{') depth++; else if (src[j] === '}') depth--; j++; }
          push(p, 'N', i);
          i = j;
          continue;
        }
        if ((c === '"' || c === "'") && src[i] === '\n') break; // not a string after all
        push(p, src[i], i);
        i++;
      }
      i++;
      p.from = from;
      out.push(p);
      continue;
    }
    i++;
  }
  return out;
}

// The words a reader sees in a Svelte template between [start, end): text runs (through inline tags and
// components, broken by block tags and {#if}-style blocks), prose attributes, and literals in {expressions}.
function template(src, start, end) {
  const out = [];
  let run = piece();
  const flush = () => { if (/[A-Za-z]/.test(run.text)) out.push(run); run = piece(); };
  let i = start;
  while (i < end) {
    if (src.startsWith('<!--', i)) { const j = src.indexOf('-->', i); i = j < 0 ? end : j + 3; continue; }
    const c = src[i];
    if (c === '{') {
      let depth = 1, j = i + 1;
      while (j < end && depth) {
        const k = src[j];
        if (k === '"' || k === "'" || k === '`') { const q = k; j++; while (j < end && src[j] !== q) { if (src[j] === '\\') j++; j++; } }
        else if (k === '{') depth++;
        else if (k === '}') depth--;
        j++;
      }
      const inner = src.slice(i + 1, j - 1).trim();
      if (/^[#:/@]/.test(inner)) flush(); // {#if}, {:else}, {/each}, {@html}: a break between runs
      else push(run, 'N', i);
      out.push(...literals(src, i + 1, j - 1, 'ts'));
      i = j;
      continue;
    }
    if (c === '<' && /[A-Za-z/]/.test(src[i + 1] ?? '')) {
      const close = src[i + 1] === '/';
      const m = /^<\/?([A-Za-z][\w:.-]*)/.exec(src.slice(i, i + 64));
      const tag = m ? m[1] : '';
      // the end of the tag, past quoted and braced attribute values
      let j = i + 1;
      while (j < end && src[j] !== '>') {
        const k = src[j];
        if (k === '"' || k === "'") { const q = k; j++; while (j < end && src[j] !== q) j++; }
        else if (k === '{') { let depth = 1; j++; while (j < end && depth) { if (src[j] === '{') depth++; else if (src[j] === '}') depth--; j++; } continue; }
        j++;
      }
      if (!close) out.push(...attributes(src, i + (m ? m[0].length : 1), j));
      const inline = INLINE_TAGS.has(tag.toLowerCase()) || /^[A-Z]/.test(tag);
      if (!inline) flush();
      else push(run, '\u0001', i); // a tag boundary: a space, and a sentence break before a capital
      i = j + 1;
      if (!close && /^(script|style)$/i.test(tag)) { const k = src.indexOf(`</${tag}`, i); i = k < 0 ? end : k; }
      continue;
    }
    push(run, c === '\n' || c === '\t' ? ' ' : c, i);
    i++;
  }
  flush();
  // entities a reader sees as characters
  // (kept the same length, so offsets still line up: the character, then zero-width spaces)
  const same = (ch) => (m) => ch + '\u200b'.repeat(m.length - 1);
  for (const p of out) p.text = p.text.replace(/&nbsp;|&#160;/g, (m) => ' '.repeat(m.length)).replace(/&(?:rsquo|lsquo|apos);/g, same("'")).replace(/&(?:amp|lt|gt|quot|hellip|mdash|ndash);/g, same('_'));
  return out;
}

function attributes(src, start, end) {
  const out = [];
  const re = /([A-Za-z_:][\w:.-]*)\s*=\s*("([^"]*)"|'([^']*)'|\{)/g;
  re.lastIndex = start;
  let m;
  while ((m = re.exec(src)) && m.index < end) {
    const name = m[1];
    if (m[2] === '{') {
      let depth = 1, j = re.lastIndex;
      while (j < end && depth) { if (src[j] === '{') depth++; else if (src[j] === '}') depth--; j++; }
      if (!CODE_ATTRS.test(name)) out.push(...literals(src, re.lastIndex, j - 1, 'ts'));
      re.lastIndex = j;
      continue;
    }
    if (CODE_ATTRS.test(name)) continue;
    const val = m[3] ?? m[4];
    const from = m.index + m[0].length - val.length - 1;
    const p = piece();
    for (let k = 0; k < val.length; k++) {
      if (val[k] === '{') { let depth = 1, j = k + 1; while (j < val.length && depth) { if (val[j] === '{') depth++; else if (val[j] === '}') depth--; j++; } push(p, 'N', from + k); k = j - 1; continue; }
      push(p, val[k], from + k);
    }
    p.attr = name.toLowerCase();
    out.push(p);
  }
  return out;
}

// Is this string something a person reads, rather than code (a class list, a key, a path, CSS, SQL)?
export function isProse(text, attr) {
  const t = text.replace(/%[-+ #0]*\d*(?:\.\d+)?[a-zA-Z]/g, 'N').trim();
  if (!/[A-Za-z]{3}/.test(t)) return false; // no word of three letters: a code or SVG path data
  if (/^(?:https?:|mailto:|\/|\.\.?\/|#|@|--)/.test(t)) return false;
  if (/var\(|[a-z-]+\s*:\s*[^;]+;|^\s*[.#][\w-]+\s*[{,]/.test(t)) return false; // CSS
  if (/^\s*(select|insert|update|delete|with|create|alter|drop|truncate|begin|commit)\s/i.test(t) || /\bFROM\s+\w|\bWHERE\b|\$\d+\b|::\w+|\bon conflict\b/.test(t)) return false; // SQL
  if (/^[\w.$-]+(?:\/[\w.$-]+)+$/.test(t)) return false; // a path
  if (attr && PROSE_ATTRS.has(attr)) return true;
  const words = t.split(/\s+/).filter(Boolean);
  if (words.length === 1) return /^[A-Z][a-z]+[.!?]?$/.test(t) || (attr === undefined ? false : /^[A-Za-z]+$/.test(t));
  if (/^[A-Z]/.test(t) || /[.!?:]$/.test(t)) return true;
  return words.some((w) => FUNCTION_WORDS.has(w.toLowerCase().replace(/[^a-z]/g, '')));
}

function lineOf(src, offset) {
  let n = 1;
  for (let i = 0; i < offset && i < src.length; i++) if (src.charCodeAt(i) === 10) n++;
  return n;
}

const SKIP_LINE_TS = /^\s*(import\b|export\s+(?:\*|\{[^}]*\})\s+from\b)|\bconsole\.\w+\(|\brequire\(|copy-lint-ignore/;
const SKIP_LINE_GO = /\b(?:log|slog)\.\w+\(|\bt\.(?:Error|Errorf|Fatal|Fatalf|Log|Logf|Skip|Skipf|Run)\(|\bpanic\(|fmt\.Errorf\([^)]*%w|^\s*import\b|^\s*"[\w./-]+"\s*$|`json:|copy-lint-ignore/;

/** Lint one file's source. Returns findings: { line, kind: 'banned'|'long'|'check', word?, write?, words?, text }. */
export function lintSource(path, src, opts = {}) {
  const maxWords = opts.maxWords ?? 25;
  const allow = new Set((opts.allow ?? []).map((w) => w.toLowerCase()));
  if (src.includes('copy-lint-ignore-file')) return [];
  const ext = extname(path);
  const lang = ext === '.go' ? 'go' : ext === '.svelte' ? 'svelte' : 'ts';
  let pieces = [];
  if (lang === 'svelte') {
    const re = /<script\b[^>]*>([\s\S]*?)<\/script>/g;
    let m;
    while ((m = re.exec(src))) { const s = m.index + m[0].indexOf('>') + 1; pieces.push(...literals(src, s, s + m[1].length, 'ts')); }
    pieces.push(...template(src, 0, src.length));
  } else {
    pieces = literals(src, 0, src.length, lang);
  }
  const lines = src.split('\n');
  const skip = lang === 'go' ? SKIP_LINE_GO : SKIP_LINE_TS;
  const findings = [];
  const seen = new Set();
  for (const p of pieces) {
    if (!p.at.length || !isProse(p.text, p.attr)) continue;
    if (lang === 'go' && !/^\s*[A-Z]/.test(p.text)) continue; // Go: errors and keys are lowercase; sentences for people start with a capital
    const startLine = lineOf(src, p.at.find((x) => x !== undefined) ?? p.from ?? 0);
    const lineAt = (k) => lineOf(src, p.at[Math.min(k, p.at.length - 1)]);
    const ignored = (ln) => skip.test(lines[ln - 1] ?? '') || /copy-lint-ignore/.test(lines[ln - 2] ?? '') || (lang === 'svelte' && /copy-lint-ignore/.test(lines[ln - 1] ?? ''));
    if (lang !== 'svelte' && ignored(startLine)) continue;
    const plain = p.text.replace(/\u0001/g, ' '); // same length, so offsets hold
    const snippet = plain.replace(/\s+/g, ' ').trim();
    for (const r of RULES) {
      if (allow.has(r.words.toLowerCase())) continue;
      const g = new RegExp(r.re.source, r.re.flags.includes('g') ? r.re.flags : r.re.flags + 'g');
      let m;
      while ((m = g.exec(plain))) {
        const ln = lineAt(m.index);
        if (ignored(ln)) continue;
        const key = `${ln}:${r.words}:${m[0].toLowerCase()}`;
        if (seen.has(key)) continue;
        seen.add(key);
        findings.push({ line: ln, kind: r.level === 'check' ? 'check' : 'banned', word: m[0], rule: r.words, write: r.write, text: snippet });
      }
    }
    // sentences: split after . ! ? followed by a space (not inside 16.63), count words with a letter or digit
    // Sentences end at . ! ? followed by a space or the end (not inside 16.63), and where a heading and its
    // line sit in two inline tags ("Check early</span><span>If a token"): a tag boundary right after a word
    // and before a capital. Each sentence is counted in words that hold a letter or digit.
    const t = p.text;
    let from = 0;
    const end = (k) => {
      const piece = t.slice(from, k);
      const words = piece.split(/[\s\u0001]+/).filter((w) => /[A-Za-z0-9]/.test(w)).length;
      if (words > maxWords) {
        const lead = piece.length - piece.replace(/^[\s\u0001]+/, '').length;
        const ln = lineAt(from + lead);
        if (!ignored(ln)) findings.push({ line: ln, kind: 'long', words, text: piece.replace(/[\s\u0001]+/g, ' ').trim() });
      }
      from = k;
    };
    for (let k = 0; k < t.length; k++) {
      const c = t[k];
      if ((c === '.' || c === '!' || c === '?') && (k + 1 === t.length || /[\s\u0001]/.test(t[k + 1]))) end(k + 1);
      else if (c === '\u0001' && k > 0 && /[^.!?:;,\s\u0001]/.test(t[k - 1]) && /^[\s\u0001]*[A-Z]/.test(t.slice(k + 1, k + 8))) end(k);
    }
    end(t.length);
  }
  return findings.sort((a, b) => a.line - b.line);
}

// ---- files and the command line -----------------------------------------------------------------------

const SKIP_DIR = /^(node_modules|generated|\.svelte-kit|build|dist|\.git|test-results|__tests__|tests?|fixtures|testdata|vendor)$/;
const SKIP_FILE = /(\.test|\.spec|_test)\.(ts|js|mjs|go)$|\.d\.ts$|\.stories?\.svelte$/;

export function files(paths) {
  const out = [];
  const walk = (p) => {
    const st = statSync(p);
    if (st.isDirectory()) { for (const e of readdirSync(p).sort()) { if (!SKIP_DIR.test(e)) walk(join(p, e)); } return; }
    if (/\.(svelte|ts|js|mjs|go)$/.test(p) && !SKIP_FILE.test(p)) out.push(p);
  };
  for (const p of paths) if (existsSync(p)) walk(p); else process.stderr.write(`copy-lint: no such path ${p}\n`);
  return out;
}

function main(argv) {
  const opts = { maxWords: 25, allow: [], warn: false, json: false };
  const paths = [];
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === '--max-words') opts.maxWords = Number(argv[++i]);
    else if (a === '--allow') opts.allow.push(...argv[++i].split(',').map((s) => s.trim()).filter(Boolean));
    else if (a === '--warn') opts.warn = true;
    else if (a === '--json') opts.json = true;
    else if (a === '-h' || a === '--help') { process.stdout.write(readFileSync(new URL(import.meta.url)).toString().split('\n').slice(1, 19).map((l) => l.replace(/^\/\/ ?/, '')).join('\n') + '\n'); return 0; }
    else paths.push(a);
  }
  if (!paths.length) paths.push('web/src');
  const all = [];
  const list = files(paths);
  for (const f of list) for (const x of lintSource(f, readFileSync(f, 'utf8'), opts)) all.push({ file: relative(process.cwd(), f), ...x });
  const n = (k) => all.filter((x) => x.kind === k).length;
  if (opts.json) process.stdout.write(JSON.stringify(all, null, 1) + '\n');
  else {
    const cut = (s) => (s.length > 140 ? s.slice(0, 137) + '...' : s);
    for (const x of all) {
      const what = x.kind === 'long' ? `long: ${x.words} words in one sentence (at most ${opts.maxWords})` : `${x.kind}: "${x.word}"; write: ${x.write}`;
      process.stdout.write(`${x.file}:${x.line}: ${what}\n    ${cut(x.text)}\n`);
    }
    process.stdout.write(`copy-lint: ${n('banned')} banned, ${n('long')} long, ${n('check')} to check, in ${list.length} files\n`);
  }
  return !opts.warn && (n('banned') || n('long')) ? 1 : 0;
}

if (process.argv[1] && import.meta.url === pathToFileURL(realpathSync(process.argv[1])).href) process.exitCode = main(process.argv.slice(2));
