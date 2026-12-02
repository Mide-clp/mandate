import { describe, expect, test } from 'vitest';
import { ageText, dateWords, hhmm } from '../../src/context/clock.svelte';
import { keyLabel, keyParts } from '../../src/context/kbd';
import { setGlossary, termFor, slugOf } from '../../src/context/glossary.svelte';
import { ui } from '../../src/context/ui.svelte';

describe('context', () => {
  test('age words', () => {
    expect(ageText(9_000)).toBe('9 s ago');
    expect(ageText(180_000)).toBe('3 min ago');
    expect(ageText(3_840_000)).toBe('1 h 04 min ago');
    expect(ageText(100_800_000)).toBe('1 d 4 h ago');
  });
  test('dates in UTC', () => {
    const d = new Date(Date.UTC(2026, 10, 8, 14, 2));
    expect(dateWords(d)).toBe('Sun 8 Nov 2026');
    expect(hhmm(d)).toBe('14:02');
  });
  test('key labels', () => {
    expect(keyLabel('esc')).toBe('Esc');
    expect(keyParts('g h')).toEqual(['G', 'H']);
  });
  test('glossary finds a term by slug or alias', () => {
    setGlossary([{ term: "Exit value", def: 'What a sale would fetch now.', also: ['liquidation value'] }]);
    expect(slugOf("Holder's share")).toBe('holders-share');
    expect(termFor('exit-value')?.term).toBe('Exit value');
    expect(termFor('Liquidation value')?.term).toBe('Exit value');
    expect(termFor('nothing')).toBeUndefined();
  });
  test('dialog blocking counts and releases once', () => {
    const a = ui.block();
    const b = ui.block();
    expect(ui.blocking).toBe(2);
    a(); a();
    expect(ui.blocking).toBe(1);
    b();
    expect(ui.blocking).toBe(0);
  });
});
