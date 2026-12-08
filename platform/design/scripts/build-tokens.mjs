// The build of the platform design system: one token set for each app on the platform.
// It reads platform/design/tokens/*.tokens.json (the single source) and writes these files into the folder of the app:
//   tokens.css   each token on :root (paper, the default), then the colour tokens resolved again against the night
//                base, under :root[data-theme="night"]. There is no prefers-color-scheme block, because each app
//                resolves "system" and always writes data-theme.
//   tokens.json  the resolved values for each theme ({ paper, night }). scripts/check-contrast.mjs reads it.
//   fonts.css    the @font-face rules for the two shared faces, which point at --font-url (default /fonts/).
// With --fonts <dir>, it also copies the shared font files (platform/design/fonts/*.woff2) into that folder.
//
//   node <repo>/platform/design/scripts/build-tokens.mjs --out <dir> [--fonts <dir>] [--font-url /fonts/]
//                                                        [--brand <file.json>] [--brand-fonts <dir>]
//
// Paths are relative to the working directory. Style Dictionary resolves from the working directory first (the
// node_modules of the app), then from platform/design. Thus an app needs no second install.
// The transforms and the two-theme output give the same CSS that the apps had before. Without --brand, the output
// does not change.
//
// BRANDS (--brand <file>). Each app keeps its own design language in one DTCG JSON brand file.
// The build merges it LAST onto the platform tokens. Top-level keys of the brand file:
//   <any token group>  for example "font", "text", "space", "radius", "layout", "color", "fg". Merged onto BOTH themes.
//                      Deep merge: groups merge key by key. A token (an object with $value) replaces the platform
//                      token fully and keeps only its $type, as the night file of the platform does.
//                      Thus a kind.* night hex in $extensions.theme.night is dropped, and the brand value also applies
//                      in night, unless the brand token has its own. New groups and tokens are added (for example
//                      layout.figure). Arrays (font stacks) replace and do not merge.
//   "paper", "night"   token groups that apply ONLY to that theme, after the shared groups.
//   "theme"            { "default": "paper" | "night" }   (default "paper"). See THEME DEFAULT below.
//   "fonts"            { "shared": true, "faces": [ { "family", "file", "weight", "style"?, "display"? } ] }
//                      faces are the woff2 files of the app. They are read from --brand-fonts <dir> (required when
//                      faces are listed) and copied next to the shared faces. Each gets an @font-face rule in
//                      fonts.css after the shared faces. "shared": false drops the shared Inter and JetBrains Mono
//                      faces (rules and copies), for an app that uses only its own faces. To use a family, point
//                      font.sans / font.mono (or a new font.* token) at it.
//   "$description", "$schema" and other $-keys at the top level are ignored.
// References ({group.name}) resolve against the merged tree for each theme.
// Thus an override of a base token (for example color.neutral.1) moves each token that references it.
// A brand token can reference platform tokens.
// Example:
//   { "theme": { "default": "night" },
//     "font": { "sans": { "$value": ["Example Grotesk", "system-ui", "sans-serif"] } },
//     "layout": { "figure": { "$value": "720px" } },
//     "night": { "color": { "neutral": { "1": { "$value": "oklch(0.150 0.005 260)" } } } },
//     "fonts": { "faces": [ { "family": "Example Grotesk", "file": "example-grotesk.woff2", "weight": "100 900" } ] } }
//
// THEME DEFAULT. In a brand build, tokens.css puts the full token set of the default theme on :root.
// It puts the tokens of the other theme that are different under :root[data-theme="<other>"]:
//   paper default -> :root + :root[data-theme="night"] (the same as without a brand);
//   night default -> :root (night) + :root[data-theme="paper"].
// data-theme="<default>" matches :root, so the two attribute values work in each case.
// The block of the other theme has the themed colour tokens, plus each non-primitive token whose value is different
// between the themes (brand overrides for one theme, and the tokens that reference them).
// The default is machine-readable as the token theme.default: --theme-default: night; in tokens.css, theme.default in
// each theme of tokens.json, and a top-level "default" key in tokens.json (brand builds only).
import { writeFileSync, mkdirSync, readdirSync, readFileSync, copyFileSync, existsSync } from 'node:fs';
import { createRequire } from 'node:module';
import { join, resolve, dirname, basename } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const args = process.argv.slice(2);
const opt = (name, d) => { const i = args.indexOf(`--${name}`); return i >= 0 ? args[i + 1] : d; };
const out = resolve(opt('out', join(here, 'build')));
const brandFile = opt('brand', null);
const brandFontsDir = opt('brand-fonts', null);
// A brand that copies its own faces needs a fonts folder. Without --fonts, it is <out>/fonts.
const fontsDir = opt('fonts', null) ?? (brandFontsDir ? join(out, 'fonts') : null);
const fontUrl = opt('font-url', '/fonts/');
const fail = (msg) => { console.error(`build-tokens: ${msg}`); process.exit(1); };

async function loadStyleDictionary() {
  for (const base of [join(process.cwd(), 'package.json'), join(here, 'package.json')]) {
    try { return (await import(pathToFileURL(createRequire(base).resolve('style-dictionary')).href)).default; } catch { /* Try the next base. */ }
  }
  throw new Error('style-dictionary not found: run npm ci in the consuming console or in platform/design');
}
const StyleDictionary = await loadStyleDictionary();

const tok = (f) => join(here, 'tokens', f);
const paperSources = ['primitives.tokens.json', 'semantic.tokens.json', 'component.tokens.json', 'kind.tokens.json', 'illustration.tokens.json'].map(tok);
const nightSources = [...paperSources, tok('theme-night.tokens.json')];

// A DEFAULT key is the value of the group itself. It is dropped from the CSS name: fg.DEFAULT -> --fg.
StyleDictionary.registerTransform({
  name: 'name/kebab-default', type: 'name',
  transform: (t) => t.path.filter((p) => p !== 'DEFAULT').join('-').toLowerCase(),
});
// kind.* tokens have their night hex in $extensions.theme.night. The night build uses it.
const swapNight = (node) => {
  for (const v of Object.values(node)) {
    if (v && typeof v === 'object') {
      if ('$value' in v && v.$extensions?.theme?.night) v.$value = v.$extensions.theme.night;
      else swapNight(v);
    }
  }
  return node;
};
StyleDictionary.registerPreprocessor({ name: 'night-extensions', preprocessor: swapNight });

const isThemed = (t) => t.path[0] !== 'color' && (t.$type === 'color' || t.type === 'color' || t.path[0] === 'shadow');

// ---- brand ----------------------------------------------------------------------------------------------------------
const THEMES = ['paper', 'night'];
const isObj = (v) => v !== null && typeof v === 'object' && !Array.isArray(v);
const isToken = (v) => isObj(v) && '$value' in v;
const clone = (v) => structuredClone(v);
// Merges b onto a in place (b has priority). Groups merge key by key. A token replaces the token value. Arrays replace.
const merge = (a, b) => {
  for (const [k, v] of Object.entries(b)) {
    if (isToken(v) && isToken(a[k])) a[k] = { ...(a[k].$type ? { $type: a[k].$type } : {}), ...clone(v) };
    else if (isObj(v) && isObj(a[k]) && !isToken(a[k])) merge(a[k], v);
    else a[k] = clone(v);
  }
  return a;
};

let brand = null;
if (brandFile) {
  let raw;
  try { raw = JSON.parse(readFileSync(resolve(brandFile), 'utf8')); } catch (e) { fail(`cannot read brand file ${brandFile}: ${e.message}`); }
  if (!isObj(raw)) fail(`brand file ${brandFile} is not a JSON object`);
  const { paper = {}, night = {}, theme = {}, fonts = {}, ...rest } = raw;
  const shared = Object.fromEntries(Object.entries(rest).filter(([k]) => !k.startsWith('$')));
  for (const [k, v] of Object.entries({ paper, night, theme, fonts })) if (!isObj(v)) fail(`brand "${k}" must be an object`);
  const extra = Object.keys(theme).filter((k) => k !== 'default');
  if (extra.length) fail(`brand "theme" takes only "default" (got ${extra.join(', ')})`);
  const def = isObj(theme.default) ? theme.default.$value : theme.default ?? 'paper';
  if (!THEMES.includes(def)) fail(`brand theme.default must be "paper" or "night" (got ${JSON.stringify(def)})`);
  const faces = fonts.faces ?? [];
  if (!Array.isArray(faces)) fail('brand fonts.faces must be an array');
  for (const f of faces) {
    if (!isObj(f) || typeof f.family !== 'string' || typeof f.file !== 'string' || f.weight === undefined) fail(`brand font face needs family, file and weight: ${JSON.stringify(f)}`);
    if (!f.file.endsWith('.woff2') || basename(f.file) !== f.file) fail(`brand font file must be a bare .woff2 file name: ${f.file}`);
  }
  if (faces.length && !brandFontsDir) fail('the brand file lists fonts.faces; pass --brand-fonts <dir> holding those woff2 files');
  if (brandFontsDir && !faces.length) fail('--brand-fonts given but the brand file lists no fonts.faces');
  for (const f of faces) if (!existsSync(join(resolve(brandFontsDir), f.file))) fail(`brand font ${f.file} not found in ${resolve(brandFontsDir)}`);
  brand = { file: resolve(brandFile), shared, perTheme: { paper, night }, def, faces, sharedFonts: fonts.shared !== false };
}

// The merged DTCG tree for one theme: platform sources, with night extensions applied, then the brand on top.
const brandTree = (theme) => {
  const tree = {};
  for (const f of theme === 'night' ? nightSources : paperSources) merge(tree, JSON.parse(readFileSync(f, 'utf8')));
  if (theme === 'night') swapNight(tree);
  merge(tree, theme === 'night' ? swapNight(clone(brand.shared)) : brand.shared); // Uses the night extension of a brand token, if it has one.
  merge(tree, { theme: { default: { $type: 'string', $value: brand.def, $description: 'The theme this app shows by default (brand build).' } } });
  merge(tree, brand.perTheme[theme]);
  return tree;
};

const make = (theme, { selector, filter }) => new StyleDictionary({
  ...(brand ? { tokens: brandTree(theme) } : { source: theme === 'night' ? nightSources : paperSources }),
  preprocessors: !brand && theme === 'night' ? ['night-extensions'] : [],
  platforms: {
    css: {
      transforms: ['attribute/cti', 'name/kebab-default', 'fontFamily/css', 'cubicBezier/css'],
      files: [{ destination: 'tmp.css', format: 'css/variables', options: { selector, outputReferences: false }, filter }],
    },
    json: {
      transforms: ['attribute/cti', 'name/kebab-default', 'fontFamily/css', 'cubicBezier/css'],
      files: [{ destination: 'tmp.json', format: 'json/nested' }],
    },
  },
  log: { verbosity: process.env.TOKENS_VERBOSE ? 'verbose' : 'silent' },
});

const render = async (sd, platform) => { await sd.hasInitialized; return (await sd.formatPlatform(platform))[0].output; };
const strip = (o) => { // json/nested keeps $-metadata. Keep only the values.
  if (o && typeof o === 'object') {
    if ('$value' in o) return o.$value;
    const r = {}; for (const [k, v] of Object.entries(o)) if (!k.startsWith('$')) r[k] = strip(v); return r;
  }
  return o;
};

let css, json;
if (!brand) {
  const paper = make('paper', { selector: ':root' });
  const night = make('night', { selector: ':root[data-theme="night"]', filter: isThemed });
  css = (await render(paper, 'css')) + '\n' + (await render(night, 'css'));
  json = { paper: strip(JSON.parse(await render(paper, 'json'))), night: strip(JSON.parse(await render(night, 'json'))) };
} else {
  const def = brand.def, other = def === 'paper' ? 'night' : 'paper';
  // Resolved values first, so the block of the other theme can have each token that is different from the default.
  const values = {};
  for (const t of THEMES) values[t] = strip(JSON.parse(await render(make(t, { selector: ':root' }), 'json')));
  const at = (tree, path) => path.reduce((n, p) => n?.[p], tree);
  const differs = (t) => t.path[0] !== 'color' && JSON.stringify(at(values[def], t.path)) !== JSON.stringify(at(values[other], t.path));
  const defSd = make(def, { selector: ':root' });
  const otherSd = make(other, { selector: `:root[data-theme="${other}"]`, filter: (t) => isThemed(t) || differs(t) });
  css = (await render(defSd, 'css')) + '\n' + (await render(otherSd, 'css'));
  json = { default: def, paper: values.paper, night: values.night };
}

// The two shared faces (Inter 4.1, JetBrains Mono 2.304): variable, Latin subsets, self-hosted, never from a font host.
const face = { 'inter-4.1-latin.woff2': ['Inter', '100 900'], 'jetbrains-mono-2.304-latin.woff2': ['JetBrains Mono', '100 800'] };
const fonts = brand && !brand.sharedFonts ? [] : readdirSync(join(here, 'fonts')).filter((f) => f.endsWith('.woff2')).sort();
const faces = [
  ...fonts.filter((f) => face[f]).map((f) => ({ family: face[f][0], weight: face[f][1], file: f })),
  ...(brand?.faces ?? []),
];
for (const f of brand?.faces ?? []) if (fonts.includes(f.file)) fail(`brand font ${f.file} has the same name as a shared font`);
const fontsCss = faces.map((f) => `@font-face { font-family: "${f.family}"; font-style: ${f.style ?? 'normal'}; font-weight: ${f.weight}; font-display: ${f.display ?? 'swap'};\n  src: url(${fontUrl}${f.file}) format("woff2"); }`).join('\n');

const head = brand
  ? `/* Generated from platform/design/tokens/*.tokens.json and the brand file ${basename(brand.file)} by platform/design/scripts/build-tokens.mjs. Do not edit; edit the platform tokens or the brand file. */\n`
  : '/* Generated from platform/design/tokens/*.tokens.json by platform/design/scripts/build-tokens.mjs. Do not edit; edit the platform tokens. */\n';
mkdirSync(out, { recursive: true });
writeFileSync(join(out, 'tokens.css'), `${head}${css}`);
writeFileSync(join(out, 'tokens.json'), JSON.stringify(json, null, 2) + '\n');
writeFileSync(join(out, 'fonts.css'), `${head}/* stylelint-disable */\n${fontsCss}\n`);
let copied = 0;
if (fontsDir) {
  const to = resolve(fontsDir);
  mkdirSync(to, { recursive: true });
  for (const f of fonts) { copyFileSync(join(here, 'fonts', f), join(to, f)); copied++; }
  for (const f of brand?.faces ?? []) { copyFileSync(join(resolve(brandFontsDir), f.file), join(to, f.file)); copied++; }
}
console.log(`platform design: tokens.css, tokens.json and fonts.css written to ${out}${brand ? ` (brand ${basename(brand.file)}, default ${brand.def})` : ''}${fontsDir ? `; ${copied} font files copied to ${resolve(fontsDir)}` : ''}`);
