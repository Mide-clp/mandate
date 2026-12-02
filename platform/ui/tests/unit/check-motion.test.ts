import { describe, expect, test } from 'vitest';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const script = fileURLToPath(new URL('../../scripts/check-motion.mjs', import.meta.url));
const run = (...args: string[]) => spawnSync(process.execPath, [script, ...args], { encoding: 'utf8' });
const fx = (d: string) => fileURLToPath(new URL(`./fixtures/${d}/`, import.meta.url));

describe('check-motion', () => {
  test('passes listed keyframes and short transitions', () => {
    const r = run('--app', 'meme', '--css', fx('css-ok'));
    expect(r.status, r.stderr).toBe(0);
    expect(r.stdout).toContain('motion ok');
  });
  test('fails long or layout transitions, over-long and unlisted keyframes', () => {
    const r = run('--app', 'meme', '--css', fx('css-bad'));
    expect(r.status).toBe(1);
    expect(r.stderr).toContain('transition over 300ms');
    expect(r.stderr).toContain('layout or colour transition');
    expect(r.stderr).toContain('animation spin runs 2000ms');
    expect(r.stderr).toContain('unlisted keyframes mystery');
  });
  test('an app sees only its own allow-lists', () => {
    const css = fx('css-ok');
    expect(run('--app', 'research', '--css', css).status).toBe(0);
  });
  test('usage error without an app', () => {
    expect(run().status).toBe(2);
  });
});
