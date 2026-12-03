// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// Typed client for the scribe editor API. The identity header is injected
// by the authenticating proxy in production; the dev server proxy does the
// same. Every call surfaces server errors as ApiError.

import type { AddonsInfo, Blocks } from './addons'
import { logoutPath, withBase } from './base'
import type { SiteInfo } from './access'
import type { ThemeInfo } from './pagetype'

export interface Frontmatter {
  title: string
  published: boolean
  date: string
  updated: string
  /** The page's stable ID, given by the server once and never changed
   * (a version 4 UUID).  Absent until the page has one. */
  id?: string
  description?: string
  author?: string
  template?: string
  /** The membership levels of site.yaml the page is for; absent for a
   * public page.  The editor keeps it through a save (the form starts
   * from the loaded front matter); 26.7 adds the control. */
  access?: string[]
  tags?: string[]
  /** Marks for the theme, written "#name" in the Tags field. */
  flags?: string[]
  /** The add-ons' blocks, by add-on name (scribe-addons(5)).  Absent
   * in a save, the server keeps the page's; {} clears them. */
  addons?: Blocks
}

export interface PageSummary {
  slug: string
  title: string
  published: boolean
  date: string
  updated: string
  /** Where the content lives: draft, published, or modified. */
  state?: 'draft' | 'published' | 'modified'
  /** The page's stable ID, when it has one. */
  id?: string
  /** The page's author, when it names one. */
  author?: string
  /** The page's tags, when it has any. */
  tags?: string[]
  /** The page's flags, when it has any. */
  flags?: string[]
  /** The membership levels the page is for; absent for a public page. */
  access?: string[]
}

export interface PageDoc {
  slug: string
  frontmatter: Frontmatter
  body: string
  etag: string
  /** Where the content lives: draft, published, or modified. */
  state?: 'draft' | 'published' | 'modified'
  /** Set when a rename moved a live page and the site could not be
   * rebuilt.  The save itself was made. */
  warning?: string
}

/** One page found by the search. */
export interface SearchHit {
  slug: string
  title: string
  state: string
  snippet: string
}

/** One entry in the history of a page. */
export interface Version {
  hash: string
  short: string
  date: string
  author: string
  message: string
}

/** A page as it was at one commit. */
export interface PageVersion {
  hash: string
  slug: string
  frontmatter: Frontmatter
  body: string
}

/** The answer to a publish or an unpublish. */
export interface PublishAnswer {
  slug: string
  published: boolean
  etag: string
  state?: 'draft' | 'published' | 'modified'
  /** The page's ID, which a first publish may have given it. */
  id?: string
  warning?: string
}

export class ApiError extends Error {
  status: number
  payload: unknown
  constructor(status: number, message: string, payload?: unknown) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.payload = payload
  }
}

/** ConflictError signals a 412: the page changed on the server. */
export class ConflictError extends ApiError {
  current: PageDoc | undefined
  constructor(payload: unknown) {
    super(412, 'conflict', payload)
    this.name = 'ConflictError'
    const p = payload as { current?: PageDoc } | undefined
    this.current = p?.current
  }
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const res = await fetch(withBase(path), {
    ...init,
    headers: {
      'Content-Type': 'application/json',
      ...(init.headers ?? {}),
    },
  })
  const payload = await readPayload(res)
  if (res.status === 412) throw new ConflictError(payload)
  if (!res.ok) throw failure(res.status, payload, 'request')
  return payload as T
}

/** The body of an answer: JSON when it parses, the text otherwise. */
async function readPayload(res: Response): Promise<unknown> {
  const text = await res.text()
  if (!text) return null
  try {
    return JSON.parse(text)
  } catch {
    return text
  }
}

/** The error for an answer that is not ok.
 *
 * A refused session sends the browser to the login page the answer
 * carries: an editor with no session is no use to anybody.  Every call,
 * uploads included, goes through here, so none of them is left showing
 * an error the user cannot act on. */
export function failure(status: number, payload: unknown, what: string): ApiError {
  const msg = (payload as { error?: string } | null)?.error ?? `${what} failed (${status})`
  if (status === 401) {
    const login = (payload as { login?: string } | null)?.login
    if (login) window.location.href = login
  }
  return new ApiError(status, msg, payload)
}

/** Who the request is from, their role, and what the role may do
 * (see roles.ts). */
export interface Me {
  user: string
  role?: string
  may?: unknown
}

export const api = {
  listPages(): Promise<PageSummary[]> {
    return request<PageSummary[]>('/api/pages')
  },

  getPage(slug: string): Promise<PageDoc> {
    return request<PageDoc>(`/api/pages/${encodeURIComponent(slug)}`)
  },

  createPage(title: string, slug?: string): Promise<PageDoc> {
    return request<PageDoc>('/api/pages', {
      method: 'POST',
      body: JSON.stringify({ title, slug }),
    })
  },

  savePage(
    slug: string,
    frontmatter: Frontmatter,
    body: string,
    etag: string,
    newSlug?: string,
    commit = true,
  ): Promise<PageDoc> {
    return request<PageDoc>(`/api/pages/${encodeURIComponent(slug)}`, {
      method: 'PUT',
      headers: { 'If-Match': etag },
      body: JSON.stringify({ frontmatter, body, slug: newSlug, commit }),
    })
  },

  deletePage(slug: string): Promise<{ ok: boolean; warning?: string }> {
    return request<{ ok: boolean; warning?: string }>(`/api/pages/${encodeURIComponent(slug)}`, {
      method: 'DELETE',
    })
  },

  setPublished(slug: string, published: boolean): Promise<PublishAnswer> {
    return request(`/api/pages/${encodeURIComponent(slug)}/${published ? 'publish' : 'unpublish'}`, {
      method: 'POST',
    })
  },

  /** The version of the server. */
  /** Sign out, and end the session the authentication service holds. */
  async logout(): Promise<void> {
    await fetch(logoutPath(), { method: 'POST', headers: { Accept: 'application/json' } })
  },

  /** The site's membership levels and its subscribe page. */
  site(): Promise<SiteInfo> {
    return request<SiteInfo>('/api/site')
  },

  /** What the site's add-ons add to the page details. */
  addons(): Promise<AddonsInfo> {
    return request<AddonsInfo>('/api/addons')
  },

  /** The site's theme and its page types. */
  theme(): Promise<ThemeInfo> {
    return request<ThemeInfo>('/api/theme')
  },

  /** Who the request is from. */
  me(): Promise<Me> {
    return request<Me>('/api/me')
  },

  serverVersion(): Promise<{ version: string }> {
    return request<{ version: string }>('/api/version')
  },

  /** Find the pages whose title or text hold every word asked for. */
  search(query: string): Promise<SearchHit[]> {
    return request<SearchHit[]>(`/api/search?q=${encodeURIComponent(query)}`)
  },

  history(slug: string): Promise<Version[]> {
    return request<Version[]>(`/api/pages/${encodeURIComponent(slug)}/history`)
  },

  /** One version of a page, as it was at a commit. */
  pageVersion(slug: string, hash: string): Promise<PageVersion> {
    return request<PageVersion>(
      `/api/pages/${encodeURIComponent(slug)}/history/${encodeURIComponent(hash)}`,
    )
  },

  restore(slug: string, hash: string): Promise<PageDoc> {
    return request<PageDoc>(`/api/pages/${encodeURIComponent(slug)}/restore`, {
      method: 'POST',
      body: JSON.stringify({ hash }),
    })
  },

  /** The path of the uploaded file, and a warning if a hook failed. */
  async uploadAsset(slug: string, file: File): Promise<{ path: string; warning?: string }> {
    const form = new FormData()
    form.append('file', file)
    const res = await fetch(withBase(`/api/assets?slug=${encodeURIComponent(slug)}`), {
      method: 'POST',
      body: form,
    })
    const payload = await readPayload(res)
    if (!res.ok) throw failure(res.status, payload, 'upload')
    return payload as { path: string; warning?: string }
  },
}
