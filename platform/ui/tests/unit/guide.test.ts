import { describe, it, expect } from 'vitest';
import { Live, fill } from '../../src/guide/live.svelte';
import { matchTerms, aliasesOf, findTerm } from '../../src/guide/glossary';

describe('guide live figures', () => {
  it('fills a figure, falls back to the phrase that names where it lives, and leaves unknown marks', () => {
    expect(fill('At most {cap}.', { cap: '$4.00' })).toBe('At most $4.00.');
    expect(fill('At most {cap}.', {}, { cap: 'the cap you set' })).toBe('At most the cap you set.');
    expect(fill('At most {other}.', {})).toBe('At most {other}.');
  });
  it('reads every source once, keeps what answered and marks ready', async () => {
    const live = new Live([async () => ({ cap: '$4.00' }), async () => { throw new Error('down'); }], { every: 'on its own schedule' });
    expect(live.ready).toBe(false);
    await live.refresh();
    expect(live.ready).toBe(true);
    expect(live.failed).toBe(false);
    expect(fill('{cap}, {every}', live)).toBe('$4.00, on its own schedule');
  });
  it('marks failed when no source answers', async () => {
    const live = new Live([async () => { throw new Error('down'); }]);
    await live.refresh();
    expect(live.ready).toBe(false);
    expect(live.failed).toBe(true);
  });
});

describe('guide glossary', () => {
  const terms = [
    { term: 'Check', def: 'A rule applied to one request.' },
    { term: 'Store', def: 'Where every request is written down.', also: ['Ledger'] },
  ];
  it('keeps a term when every typed word starts a word in it, its other names or its definition', () => {
    expect(matchTerms(terms, 'led').map((t) => t.term)).toEqual(['Store']);
    expect(matchTerms(terms, 'req wri').map((t) => t.term)).toEqual(['Store']);
    expect(matchTerms(terms, 'quest')).toEqual([]);
    expect(matchTerms(terms, '')).toHaveLength(2);
  });
  it('finds a term by its slug or another name', () => {
    expect(aliasesOf(terms[1])).toEqual(['ledger']);
    expect(findTerm(terms, 'ledger')?.term).toBe('Store');
    expect(findTerm(terms, 'check')?.term).toBe('Check');
  });
});
