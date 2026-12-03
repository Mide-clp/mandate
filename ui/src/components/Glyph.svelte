<!--
  Glyph: Lucide only, 16 or 20 px. 16 px keeps Lucide's stroke 2 (1.33 px drawn, between Inter 14 regular and medium
  stems); 20 px draws an absolute 1.5 px stroke, because the scaled 1.67 px read 36 percent heavier than the 14 px
  label beside it (component-icon). Colour comes from the surrounding text (currentColor),
  so a semantic glyph sits in the same fg.{s} as its word and colour is never the only signal.
  The name set is closed; a new glyph is one import and one map line here (the documented extension point).
  Props: name, size (16 | 20), label (sets aria-label; without it the glyph is decorative).
-->
<script lang="ts" module>
  import Activity from '@lucide/svelte/icons/activity';
  import ArrowDown from '@lucide/svelte/icons/arrow-down';
  import ArrowDownRight from '@lucide/svelte/icons/arrow-down-right';
  import ArrowUp from '@lucide/svelte/icons/arrow-up';
  import ArrowRight from '@lucide/svelte/icons/arrow-right';
  import ArrowUpRight from '@lucide/svelte/icons/arrow-up-right';
  import Ban from '@lucide/svelte/icons/ban';
  import BookOpen from '@lucide/svelte/icons/book-open';
  import Check from '@lucide/svelte/icons/check';
  import ChevronDown from '@lucide/svelte/icons/chevron-down';
  import ChevronRight from '@lucide/svelte/icons/chevron-right';
  import ChevronUp from '@lucide/svelte/icons/chevron-up';
  import CircleAlert from '@lucide/svelte/icons/circle-alert';
  import CircleDot from '@lucide/svelte/icons/circle-dot';
  import CircleHelp from '@lucide/svelte/icons/circle-help';
  import CircleMinus from '@lucide/svelte/icons/circle-minus';
  import CircleX from '@lucide/svelte/icons/circle-x';
  import Clock from '@lucide/svelte/icons/clock';
  import Coins from '@lucide/svelte/icons/coins';
  import Copy from '@lucide/svelte/icons/copy';
  import Ellipsis from '@lucide/svelte/icons/ellipsis';
  import FileX from '@lucide/svelte/icons/file-x';
  import Hand from '@lucide/svelte/icons/hand';
  import House from '@lucide/svelte/icons/house';
  import Info from '@lucide/svelte/icons/info';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import Maximize from '@lucide/svelte/icons/maximize';
  import Minimize from '@lucide/svelte/icons/minimize';
  import Minus from '@lucide/svelte/icons/minus';
  import Moon from '@lucide/svelte/icons/moon';
  import OctagonAlert from '@lucide/svelte/icons/octagon-alert';
  import PanelLeft from '@lucide/svelte/icons/panel-left';
  import PanelLeftClose from '@lucide/svelte/icons/panel-left-close';
  import Pause from '@lucide/svelte/icons/pause';
  import Play from '@lucide/svelte/icons/play';
  import Plus from '@lucide/svelte/icons/plus';
  import RotateCw from '@lucide/svelte/icons/rotate-cw';
  import Search from '@lucide/svelte/icons/search';
  import SlidersHorizontal from '@lucide/svelte/icons/sliders-horizontal';
  import Square from '@lucide/svelte/icons/square';
  import Sun from '@lucide/svelte/icons/sun';
  import Text from '@lucide/svelte/icons/text';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
  import X from '@lucide/svelte/icons/x';
  // Research area (revamp/research): stage glyphs for the lists.
  import Eye from '@lucide/svelte/icons/eye';
  import Sparkles from '@lucide/svelte/icons/sparkles';
  import ScanSearch from '@lucide/svelte/icons/scan-search';
  import FlaskConical from '@lucide/svelte/icons/flask-conical';
  import ShieldCheck from '@lucide/svelte/icons/shield-check';
  import ShieldX from '@lucide/svelte/icons/shield-x';
  import ExternalLink from '@lucide/svelte/icons/external-link';
  import Maximize2 from '@lucide/svelte/icons/maximize-2';
  import Minimize2 from '@lucide/svelte/icons/minimize-2';
  import ZoomIn from '@lucide/svelte/icons/zoom-in';
  import ZoomOut from '@lucide/svelte/icons/zoom-out';
  import Tag from '@lucide/svelte/icons/tag';
  import Columns2 from '@lucide/svelte/icons/columns-2';
  import ChevronLeft from '@lucide/svelte/icons/chevron-left';
  import Lock from '@lucide/svelte/icons/lock';
  import LockOpen from '@lucide/svelte/icons/lock-open';
  import EyeOff from '@lucide/svelte/icons/eye-off';
  // Records (stage pages, 12 Oct 2026): the section that keeps the full lists.
  import Archive from '@lucide/svelte/icons/archive';
  // Stocks (12 Oct 2026): ticking several to research together, and a company's filings.
  import ListChecks from '@lucide/svelte/icons/list-checks';
  import FileText from '@lucide/svelte/icons/file-text';
  // Notifications (15 Oct 2026): the top bar's bell.
  import Bell from '@lucide/svelte/icons/bell';
  import Scale from '@lucide/svelte/icons/scale';
  import Ruler from '@lucide/svelte/icons/ruler';
  import DraftingCompass from '@lucide/svelte/icons/drafting-compass';
  import ChartLine from '@lucide/svelte/icons/chart-line';
  import Database from '@lucide/svelte/icons/database';
  import Wallet from '@lucide/svelte/icons/wallet';
  import CircleUser from '@lucide/svelte/icons/circle-user';
  import Lightbulb from '@lucide/svelte/icons/lightbulb';
  import RotateCcw from '@lucide/svelte/icons/rotate-ccw';
  import ChevronsUpDown from '@lucide/svelte/icons/chevrons-up-down';
  import Box from '@lucide/svelte/icons/box';

  export const glyphs = {
    activity: Activity, 'arrow-down': ArrowDown, 'arrow-down-right': ArrowDownRight, 'arrow-right': ArrowRight, 'arrow-up': ArrowUp, 'arrow-up-right': ArrowUpRight,
    ban: Ban, 'book-open': BookOpen, check: Check, 'chevron-down': ChevronDown, 'chevron-right': ChevronRight, 'chevron-up': ChevronUp,
    'circle-alert': CircleAlert, 'circle-dot': CircleDot, 'circle-help': CircleHelp, 'circle-minus': CircleMinus, 'circle-x': CircleX,
    clock: Clock, coins: Coins, copy: Copy, ellipsis: Ellipsis, 'file-x': FileX, hand: Hand, house: House, info: Info,
    'loader-circle': LoaderCircle, maximize: Maximize, minimize: Minimize, minus: Minus, moon: Moon, 'octagon-alert': OctagonAlert, 'panel-left': PanelLeft, 'panel-left-close': PanelLeftClose,
    pause: Pause, play: Play, plus: Plus, 'rotate-cw': RotateCw, search: Search, 'sliders-horizontal': SlidersHorizontal, square: Square, sun: Sun,
    text: Text, 'triangle-alert': TriangleAlert, x: X,
    eye: Eye, sparkles: Sparkles, 'scan-search': ScanSearch, 'flask-conical': FlaskConical, 'shield-check': ShieldCheck, 'shield-x': ShieldX, 'external-link': ExternalLink,
    'maximize-2': Maximize2, 'minimize-2': Minimize2, 'zoom-in': ZoomIn, 'zoom-out': ZoomOut, 'tag': Tag, 'columns-2': Columns2, 'chevron-left': ChevronLeft,
    lock: Lock, 'lock-open': LockOpen, 'eye-off': EyeOff, archive: Archive, 'list-checks': ListChecks, 'file-text': FileText, bell: Bell,
    // Tare (R4): places and chart tools
    scale: Scale, ruler: Ruler, 'drafting-compass': DraftingCompass, 'chart-line': ChartLine, database: Database, wallet: Wallet, 'circle-user': CircleUser, lightbulb: Lightbulb, 'rotate-ccw': RotateCcw, 'chevrons-up-down': ChevronsUpDown, box: Box,
  } as const;
  export type GlyphName = keyof typeof glyphs;
  export const glyphNames = Object.keys(glyphs) as GlyphName[];
</script>

<script lang="ts">
  let { name, size = 16, label, class: className = '' }: { name: GlyphName; size?: 16 | 20; label?: string; class?: string } = $props();
  const Icon = $derived(glyphs[name]);
</script>

<!-- Decorative glyphs are role="presentation" rather than aria-hidden, so the one illustration stays the only
     svg[aria-hidden="true"] on a page (the empty states skill's first-run test counts its six paths). -->
<Icon {size} strokeWidth={size === 20 ? 1.5 : 2} absoluteStrokeWidth={size === 20} aria-label={label} role={label ? 'img' : 'presentation'} focusable="false" class="glyph {className}" data-glyph={name} />

<style>
  :global(.glyph) { display: inline-block; flex: none; vertical-align: -0.1875em; }
</style>
