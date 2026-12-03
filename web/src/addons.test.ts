// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  AddonSilent,
  askChoices,
  askInfo,
  blockFields,
  blockKey,
  blockValue,
  choicesAsLevels,
  ownField,
  withBlockValue,
  type AddonsInfo,
} from './addons'

const info: AddonsInfo = {
  restricted: 'populi',
  fields: [
    { addon: 'populi', key: 'access', choices: '/membership/api/levels', info: '/membership/api/describe' },
    { addon: 'populi', key: 'tags', info: '/membership/api/describe' },
    { addon: 'populi', key: 'populi.plan', label: 'Plan', kind: 'text' },
  ],
}

describe('add-on blocks', () => {
  it('splits a block field key', () => {
    expect(blockKey('populi.plan')).toEqual(['populi', 'plan'])
    expect(blockKey('tags')).toBeNull()
    expect(blockKey('.x')).toBeNull()
    expect(blockKey('x.')).toBeNull()
  })

  it('reads and writes a value, keeping the rest', () => {
    const blocks = { populi: { plan: 'gold', other: 1 }, shop: { price: 3 } }
    expect(blockValue(blocks, 'populi.plan')).toBe('gold')
    expect(blockValue(undefined, 'populi.plan')).toBeUndefined()
    expect(withBlockValue(blocks, 'populi.plan', 'silver')).toEqual({ populi: { plan: 'silver', other: 1 }, shop: { price: 3 } })
    // The page's blocks are not changed in place.
    expect(blocks.populi.plan).toBe('gold')
  })

  it('drops a value that is nothing, and a block left empty', () => {
    expect(withBlockValue({ populi: { plan: 'gold', other: 1 } }, 'populi.plan', '')).toEqual({ populi: { other: 1 } })
    expect(withBlockValue({ populi: { plan: 'gold' } }, 'populi.plan', false)).toBeUndefined()
    expect(withBlockValue({ populi: { tiers: ['a'] }, shop: { x: 1 } }, 'populi.tiers', [])).toEqual({ shop: { x: 1 } })
    expect(withBlockValue(undefined, 'populi.flag', true)).toEqual({ populi: { flag: true } })
  })

  it('finds the fields', () => {
    expect(ownField(info, 'access')?.choices).toBe('/membership/api/levels')
    expect(ownField(null, 'tags')).toBeUndefined()
    expect(blockFields(info).map((f) => f.key)).toEqual(['populi.plan'])
    expect(choicesAsLevels([{ name: 'gold' }, { name: 'basic', label: 'Basic' }])).toEqual([
      { name: 'gold', label: 'gold' },
      { name: 'basic', label: 'Basic' },
    ])
  })
})

describe('asking an add-on', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('posts the page and reads the answer', async () => {
    const fetch = vi.fn(async () => new Response(JSON.stringify({ text: 'Public.' }), { status: 200 }))
    vi.stubGlobal('fetch', fetch)
    await expect(askInfo(info.fields[1], 'p', { title: 'P' })).resolves.toEqual({ text: 'Public.' })
    const [url, init] = fetch.mock.calls[0] as unknown as [string, RequestInit]
    expect(url).toBe('/membership/api/describe')
    expect(init.method).toBe('POST')
    expect(JSON.parse(init.body as string)).toEqual({ slug: 'p', frontmatter: { title: 'P' } })
  })

  it('says which add-on did not answer', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response('down', { status: 502 })))
    await expect(askChoices(info.fields[0])).rejects.toThrow(new AddonSilent('populi did not answer (502)'))
    vi.stubGlobal('fetch', vi.fn(async () => { throw new TypeError('network') }))
    await expect(askChoices(info.fields[0])).rejects.toThrow('populi did not answer')
  })
})
