// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// What the site's add-ons add to the page details (scribe-addons(5),
// FIELDS): a field of an add-on's own block, the choices of Access, and
// what the add-on has to say of a field, behind its i button.  The
// editor asks the add-on itself, on the editor's host; what must be
// refused is refused by the add-on's hooks on the server, so all of
// this is advice.

import type { Level } from './access'

/** A field, as GET /api/addons answers it. */
export interface AddonField {
  /** The add-on's name. */
  addon: string
  /** "tags", "access", or "<add-on>.<key>" of the add-on's block. */
  key: string
  label?: string
  kind?: 'text' | 'checks' | 'choice' | 'flag'
  /** Where to ask the choices of a checks field or of access. */
  choices?: string
  /** Where to ask what to say of the field. */
  info?: string
}

/** GET /api/addons. */
export interface AddonsInfo {
  /** The add-on that serves the restricted pages; "" when none does. */
  restricted: string
  fields: AddonField[]
}

/** A choice, as an add-on's choices address answers. */
export interface Choice {
  name: string
  label?: string
  note?: string
}

/** What an add-on says of a field: text for the i button, or an error,
 * shown in red under it. */
export interface Info {
  text?: string
  error?: string
}

/** The add-ons' blocks of a page's front matter, by add-on name. */
export type Blocks = Record<string, Record<string, unknown>>

/** The add-on and the key of a field of an add-on's block; null for a
 * field of scribe's. */
export function blockKey(key: string): [string, string] | null {
  const i = key.indexOf('.')
  if (i <= 0 || i === key.length - 1) return null
  return [key.slice(0, i), key.slice(i + 1)]
}

/** A block field's value in the page's blocks. */
export function blockValue(blocks: Blocks | undefined, key: string): unknown {
  const k = blockKey(key)
  if (!k) return undefined
  return blocks?.[k[0]]?.[k[1]]
}

/** An entry of a choice field's menu. */
export interface ChoiceOption {
  value: string
  label: string
  note?: string
}

/** A choice field's menu, for the page's value: the add-on's choices in
 * its order.  The choice named "" stands for the key's absence; with
 * none, an empty entry stands for it while the page has no value.  A
 * value the choices do not list (or every value, while the add-on gives
 * none) is an entry of its own, shown as itself, so a save keeps it.
 * selected is the entry the page has. */
export function choiceOptions(choices: Choice[] | undefined, value: unknown): { options: ChoiceOption[]; selected: string } {
  const selected = value === undefined || value === null ? '' : String(value)
  const options: ChoiceOption[] = (choices ?? []).map((c) => ({ value: c.name, label: c.label || c.name, ...(c.note ? { note: c.note } : {}) }))
  if (!options.some((o) => o.value === selected)) {
    if (selected === '') options.unshift({ value: '', label: '' })
    else options.push({ value: selected, label: selected })
  }
  return { options, selected }
}

/** Whether a value is nothing, which a block does not keep: an empty
 * text or list, false, or none. */
function empty(v: unknown): boolean {
  return v === undefined || v === null || v === false || v === '' || (Array.isArray(v) && v.length === 0)
}

/** The blocks with a field's value set, or taken out when it is nothing;
 * a block left with no keys goes too.  The other blocks, and the keys
 * the editor shows no field for, are kept as they were. */
export function withBlockValue(blocks: Blocks | undefined, key: string, value: unknown): Blocks | undefined {
  const k = blockKey(key)
  if (!k) return blocks
  const [addon, name] = k
  const out: Blocks = { ...(blocks ?? {}) }
  const block = { ...(out[addon] ?? {}) }
  if (empty(value)) delete block[name]
  else block[name] = value
  if (Object.keys(block).length === 0) delete out[addon]
  else out[addon] = block
  return Object.keys(out).length === 0 ? undefined : out
}

/** An add-on's choices for Access, as the levels the Access boxes are
 * drawn from. */
export function choicesAsLevels(choices: Choice[]): Level[] {
  return choices.map((c) => ({ name: c.name, label: c.label || c.name }))
}

/** An add-on's field of scribe's (tags, access), if it adds one. */
export function ownField(info: AddonsInfo | null, key: 'tags' | 'access'): AddonField | undefined {
  return info?.fields.find((f) => f.key === key)
}

/** The fields of the add-ons' own blocks, in order. */
export function blockFields(info: AddonsInfo | null): AddonField[] {
  return (info?.fields ?? []).filter((f) => blockKey(f.key) !== null)
}

/** Why an add-on did not answer, for the field. */
export class AddonSilent extends Error {}

/** An add-on's refusal, in its own words ({"error"} with a status that
 * is not 2xx), for the field. */
export class AddonRefused extends Error {}

async function ask<T>(addon: string, url: string, init?: RequestInit): Promise<T> {
  let res: Response
  try {
    res = await fetch(url, { credentials: 'same-origin', ...init, headers: { Accept: 'application/json', ...(init?.headers ?? {}) } })
  } catch {
    throw new AddonSilent(`${addon} did not answer`)
  }
  if (!res.ok) {
    // An add-on that refuses with {"error": "..."} did answer: its
    // words are the field's error.  Anything else did not.
    let said: unknown
    try {
      said = await res.json()
    } catch {
      said = undefined
    }
    const error = (said as { error?: unknown } | undefined)?.error
    if (typeof error === 'string' && error.trim() !== '') throw new AddonRefused(error)
    throw new AddonSilent(`${addon} did not answer (${res.status})`)
  }
  try {
    return (await res.json()) as T
  } catch {
    throw new AddonSilent(`${addon} answered with something that is not JSON`)
  }
}

/** The choices of a field, from its add-on. */
export function askChoices(f: AddonField): Promise<Choice[]> {
  return ask<Choice[]>(f.addon, f.choices as string)
}

/** What the add-on says of a field, for a page as it is in the details. */
export function askInfo(f: AddonField, slug: string, frontmatter: unknown): Promise<Info> {
  return ask<Info>(f.addon, f.info as string, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ slug, frontmatter }),
  })
}
