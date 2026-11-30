// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The open document's state after each server answer.
//
// app.ts holds the document and wires it to the page; the rules for what
// changes when the server answers live here, apart from the DOM, so that
// they can be tested.  Nothing here touches the editor component.

import { tagsField } from './slug'
import type { PageDoc, PublishAnswer } from './api'
import { authorField } from './author'

/** The document after a publish or an unpublish.
 *
 * The etag covers the live file and the working copy, and both change
 * when a page is published, so the answer's etag replaces the old one:
 * keeping the old one makes every later save a conflict. */
export function afterPublish(doc: PageDoc, res: PublishAnswer): PageDoc {
  return {
    ...doc,
    etag: res.etag,
    state: res.state ?? (res.published ? 'published' : 'draft'),
    // A first publish may have given the page its ID.
    frontmatter: { ...doc.frontmatter, published: res.published, ...(res.id ? { id: res.id } : {}) },
  }
}

/** The values of the front-matter form for a document. */
export interface FormFields {
  title: string
  description: string
  author: string
  /** The day of the page, as the date input shows it (YYYY-MM-DD). */
  date: string
  template: string
  slug: string
  /** The tags, comma separated, then the flags as "#name". */
  tags: string
  /** The page's ID, shown and never edited; '' when it has none. */
  id: string
}

/** Who is editing, and what they typed in the author field. */
export interface AuthorContext {
  user: string
  typedAuthor: string
  authorEdited: boolean
}

/** Every field of the form, filled from a document.
 *
 * Opening a page, reloading the server's version and restoring an
 * earlier one all fill the form through this, so none of them can leave
 * a field showing the page that was open before. */
export function formFields(doc: PageDoc, who: AuthorContext): FormFields {
  const fm = doc.frontmatter
  return {
    title: fm.title,
    description: fm.description ?? '',
    author: authorField(fm.author, who.user, who.typedAuthor, who.authorEdited),
    date: dayOf(fm.date),
    template: fm.template ?? '',
    slug: doc.slug,
    tags: tagsField(fm.tags, fm.flags),
    id: fm.id ?? '',
  }
}

/** The day of a stored timestamp, in the timestamp's own offset. */
export function dayOf(stored: string): string {
  return (stored ?? '').slice(0, 10)
}

/** The timestamp to save, given the stored one and the day in the form.
 *
 * The form shows only the day.  A day that was not changed keeps the
 * stored timestamp exactly, so a save does not move the page; a changed
 * day keeps the stored time of day and offset. */
export function dateFor(stored: string, day: string): string {
  if (!day || day === dayOf(stored)) return stored
  const rest = /^\d{4}-\d{2}-\d{2}(T.+)$/.exec(stored ?? '')
  return day + (rest ? rest[1] : 'T00:00:00Z')
}
