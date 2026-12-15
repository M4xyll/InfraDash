import { describe, expect, it } from 'vitest'

import { normalizeForSearch, paletteFilter, rankCommands } from './paletteFilter'

describe('paletteFilter', () => {
  it('shows everything for an empty search', () => {
    expect(paletteFilter('nav:servers', '', ['Servers'])).toBe(1)
    expect(paletteFilter('nav:servers', '   ', ['Servers'])).toBe(1)
  })

  it('does not fuzzy-match scattered letters', () => {
    expect(paletteFilter('action:tv', 'pve', ['Open TV mode'])).toBe(0)
  })

  it('requires every word to match', () => {
    expect(paletteFilter('action:add-server', 'add server', ['Add server'])).toBeGreaterThan(0)
    expect(paletteFilter('action:add-server', 'add subnet', ['Add server'])).toBe(0)
  })

  it('searches keywords rather than the text when keywords are given', () => {
    expect(paletteFilter('nav:servers', 'nav', ['Servers', 'Infrastructure'])).toBe(0)
    expect(paletteFilter('nav:servers', 'infra', ['Servers', 'Infrastructure'])).toBeGreaterThan(0)
  })

  it('falls back to the value without keywords', () => {
    expect(paletteFilter('Servers', 'serv')).toBe(1)
  })

  it('ranks label starts above word starts above inner matches', () => {
    const start = paletteFilter('a', 'ser', ['Servers'])
    const word = paletteFilter('b', 'ser', ['Add server'])
    const inner = paletteFilter('c', 'ser', ['Reserved ranges'])
    expect(start).toBeGreaterThan(word)
    expect(word).toBeGreaterThan(inner)
    expect(inner).toBeGreaterThan(0)
  })

  it('treats dashes and dots as word boundaries', () => {
    expect(paletteFilter('r', 'par', ['pve-par-01'])).toBe(0.8)
  })

  it('ignores case and accents', () => {
    expect(paletteFilter('n', 'RESEAU', ['Réseau'])).toBe(1)
    expect(normalizeForSearch('Sauvegardes Éphémères')).toBe('sauvegardes ephemeres')
  })
})

describe('rankCommands', () => {
  const items = [
    { id: 'reserved', words: ['Reserved ranges'] },
    { id: 'add', words: ['Add server'] },
    { id: 'servers', words: ['Servers'] },
    { id: 'tv', words: ['Open TV mode'] },
  ]
  const words = (i: (typeof items)[number]) => i.words

  it('returns everything, in order, for an empty query', () => {
    expect(rankCommands(items, ' ', words).map((i) => i.id)).toEqual([
      'reserved',
      'add',
      'servers',
      'tv',
    ])
  })

  it('drops non-matches and puts the best match first', () => {
    expect(rankCommands(items, 'ser', words).map((i) => i.id)).toEqual([
      'servers',
      'add',
      'reserved',
    ])
  })

  it('keeps the original order between equal scores', () => {
    const same = [
      { id: 'a', words: ['Backups'] },
      { id: 'b', words: ['Backup targets'] },
    ]
    expect(rankCommands(same, 'back', (i) => i.words).map((i) => i.id)).toEqual(['a', 'b'])
  })
})
