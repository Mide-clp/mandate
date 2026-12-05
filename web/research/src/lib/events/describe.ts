import type { MandateEvent } from './types';

/** Turns an event into one line, a glyph, a tone and a link. New topics get a row here before they get a screen. */
export function describe(e: MandateEvent): { text: string; glyph: string; tone: string; href?: string } {
  const p = e.payload as Record<string, string | number | boolean | null | undefined>;
  const name = String(p.subject_name ?? p.name ?? p.identifier ?? '');
  switch (e.topic) {
    case 'job.claimed': return { text: `${p.kind} job claimed${name ? ` for ${name}` : ''}`, glyph: '▶', tone: 'live', href: `/research/admin/runs` };
    case 'job.interrupted': return { text: `${p.kind} job interrupted by a restart${name ? ` on ${name}` : ''}, picked up again`, glyph: '↻', tone: '', href: `/research/admin/queue` };
    case 'job.finished': return { text: `${p.kind} job ${p.status}${p.error ? `: ${p.error}` : ''}`, glyph: p.status === 'done' ? '✓' : '!', tone: p.status === 'done' ? 'up' : 'warn', href: `/research/admin/runs` };
    case 'run.started': return { text: `${p.role ?? 'run'} on ${p.model}${name ? ` for ${name}` : ''}`, glyph: '▶', tone: 'live', href: `/research/admin/runs/${e.entity_id}` };
    case 'run.finished': return { text: `${p.role ?? 'run'} ${p.status} · ${p.turns ?? 0} turns · ${p.cost_usd ?? '?'} USD`, glyph: p.status === 'done' ? '✓' : '!', tone: p.status === 'done' ? 'up' : 'warn', href: `/research/admin/runs/${e.entity_id}` };
    case 'execute_tool': return { text: `${p.role ?? ''} ${p.tool} ${String(p.summary ?? '')}`.trim(), glyph: '›', tone: '', href: `/research/admin/runs/${e.entity_id}` };
    case 'evidence.added': return { text: `${p.count} evidence rows from ${p.role ?? 'gate'}${name ? ` on ${name}` : ''}`, glyph: '+', tone: '', href: `/research/admin/runs/${e.entity_id}` };
    case 'report.created': return { text: `report for ${name}: ${p.direction ?? ''} ${p.confidence ?? ''}`.trim(), glyph: '§', tone: 'up', href: `/research/coin/${p.subject_id ?? ''}` };
    case 'report.scored': return { text: `score ${p.score_total} for ${name} (${p.version})`, glyph: '#', tone: '', href: `/research/coin/${p.subject_id ?? ''}` };
    case 'gate.decided': return { text: `${name || e.entity_id.slice(0, 8)} ${p.passed ? 'gated' : 'dropped'}${p.reason ? `: ${p.reason}` : ''}`, glyph: p.passed ? '✓' : '×', tone: p.passed ? 'up' : 'down', href: `/research/ideas` };
    case 'scout.verdict': return { text: `initial screen ${name}: priority ${p.priority} ${p.one_line ?? ''}`, glyph: '◇', tone: Number(p.priority) >= 2 ? 'up' : '', href: `/research/ideas` };
    case 'bundle.started': return { text: `deep dive started for ${name}`, glyph: '▶', tone: 'live', href: `/research/deep-dive/${e.entity_id}` };
    case 'bundle.finished': return { text: `deep dive ${p.status} for ${name} · ${p.cost_usd ?? '?'} USD`, glyph: p.status === 'done' ? '✓' : '!', tone: p.status === 'done' ? 'up' : 'warn', href: `/research/deep-dive/${e.entity_id}` };
    case 'provider.cooldown': return { text: `${e.entity_id} ${p.available ? 'available' : 'in cooldown'}${p.reason ? `: ${p.reason}` : ''}`, glyph: '!', tone: p.available ? 'up' : 'warn', href: `/research/admin/ops` };
    case 'kill_switch': return { text: `kill switch ${p.value ? 'ENGAGED' : 'released'}`, glyph: '■', tone: p.value ? 'down' : 'up', href: `/research/admin/ops` };
    default: return { text: JSON.stringify(e.payload).slice(0, 140), glyph: '·', tone: '' };
  }
}
