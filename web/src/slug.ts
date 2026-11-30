// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// Slug helpers. The rules here must match internal/api/server.go's
// slugify exactly, otherwise the client would show a slug the server
// refuses (or silently rewrites).

/** Turn a title into a slug: lowercase, non-alphanumerics become dashes. */
export function slugify(s: string): string {
  let out = ''
  let prevDash = true
  for (const r of s.toLowerCase()) {
    if ((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')) {
      out += r
      prevDash = false
    } else if (!prevDash) {
      out += '-'
      prevDash = true
    }
  }
  out = out.replace(/^-+/, '').replace(/-+$/, '')
  if (out.length > 55) out = out.slice(0, 55).replace(/-+$/, '')
  return out
}

/** Whether a slug is acceptable to the server. */
export function validSlug(s: string): boolean {
  return /^[a-z0-9][a-z0-9-]{0,63}$/.test(s)
}

/** Normalize a tag the way the server does: lowercase, dash-separated. */
export function normalizeTag(t: string): string {
  let out = ''
  let prevDash = true
  for (const r of t.trim().toLowerCase()) {
    if ((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')) {
      out += r
      prevDash = false
    } else if (!prevDash) {
      out += '-'
      prevDash = true
    }
  }
  out = out.replace(/^-+/, '').replace(/-+$/, '')
  if (out.length > 64) out = out.slice(0, 64).replace(/-+$/, '')
  return out
}

/** The Tags field split the way the server splits it: an entry that
 * starts with "#" is a flag, the rest are tags, each normalized. */
export function splitTagsField(text: string): { tags: string[]; flags: string[] } {
  const tags: string[] = []
  const flags: string[] = []
  for (const raw of text.split(',')) {
    const t = raw.trim()
    if (t.startsWith('#')) flags.push(t.slice(1))
    else tags.push(t)
  }
  return { tags: normalizeTags(tags.join(',')), flags: normalizeTags(flags.join(',')) }
}

/** What the Tags field shows: the tags, then the flags as "#name". */
export function tagsField(tags: string[] | undefined, flags: string[] | undefined): string {
  return [...(tags ?? []), ...(flags ?? []).map((f) => '#' + f)].join(', ')
}

/** Normalize a comma-separated tag list the way the server does. */
export function normalizeTags(tags: string): string[] {
  const out: string[] = []
  const seen = new Set<string>()
  for (const raw of tags.split(',')) {
    const t = normalizeTag(raw)
    if (!t || seen.has(t)) continue
    seen.add(t)
    out.push(t)
  }
  return out
}
