// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The Page type menu.
//
// A page's type is its template: field, which the theme declares in its
// theme.yaml.  An empty field is the type page, and stays empty, so that
// opening and saving a page does not add a line to its front matter.

/** A page type, as GET /api/theme answers it. */
export interface PageType {
  name: string
  label: string
  description?: string
}

/** The site's theme, as GET /api/theme answers it. */
export interface ThemeInfo {
  dir: string
  name: string
  description?: string
  types: PageType[]
}

export interface TypeOption {
  value: string
  label: string
  description: string
  /** The page names a type the theme does not have. */
  missing: boolean
}

/** The choices for a page whose template: is current. */
export function typeOptions(theme: ThemeInfo | null, current: string): TypeOption[] {
  const types = theme?.types ?? []
  const out: TypeOption[] = types.map((t) => ({
    // The type page is the empty field, unless the page spells it out.
    value: t.name === 'page' && current !== 'page' ? '' : t.name,
    label: t.label,
    description: t.description ?? '',
    missing: false,
  }))
  const known = current === '' || types.some((t) => t.name === current)
  if (!known || (theme === null && current !== '')) {
    out.push({
      value: current,
      label: theme ? `${current} (not in this theme)` : current,
      description: theme
        ? `The theme ${theme.name} has no page type "${current}": the site will not build until this is changed.`
        : '',
      missing: theme !== null,
    })
  }
  if (out.length === 0) out.push({ value: '', label: 'page', description: '', missing: false })
  return out
}
