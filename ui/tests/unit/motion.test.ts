import { describe, expect, test } from 'vitest';
import { pressScript, SAFETY_MS } from '../../src/motion/press';
import { RESEARCH_HOME } from '../../src/motion/entrance';

describe('motion', () => {
  test('the press script names its key, its path and the safety timeout', () => {
    const s = pressScript('meme.press', '/meme/');
    expect(s).toContain('"meme.press"');
    expect(s).toContain('"/meme/"');
    expect(s).toContain(String(SAFETY_MS));
    expect(() => new Function(s)).not.toThrow();
  });
  test('the research Home targets stay the defaults', () => {
    expect(RESEARCH_HOME.key).toBe('longtail.press');
    expect(RESEARCH_HOME.head).toContain('HomeHero');
  });
});
