// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The Markdown view: the page's body as plain text, for when the
// formatted editor is in the way.
//
// It is the body only.  The front matter stays in the form above the
// page, as it does in the formatted editor, and the server puts the two
// together.  What is typed here is saved exactly as typed; it is the
// formatted editor that writes its own canonical form, once the page is
// switched back to it and edited there.
//
// The DOM wiring is in app.ts; what can be worked out without it lives
// here, so it can be tested.

const KEY = 'scribe.view'

/** The view the reader chose last, kept in the browser: it is their
 * own preference, not the page's.  'formatted' when nothing is stored,
 * or the browser refuses storage. */
export function loadView(): 'formatted' | 'markdown' {
  try {
    return window.localStorage.getItem(KEY) === 'markdown' ? 'markdown' : 'formatted'
  } catch {
    return 'formatted'
  }
}

export function saveView(view: 'formatted' | 'markdown'): void {
  try {
    if (view === 'markdown') window.localStorage.setItem(KEY, view)
    else window.localStorage.removeItem(KEY)
  } catch {
    // No storage: the choice lasts as long as the page.
  }
}

/** The Markdown for an uploaded image.  The alt text is the file's
 * name, which may hold anything: brackets and backslashes are escaped,
 * so they cannot end it early, and a line break becomes a space. */
export function imageMarkdown(src: string, alt: string): string {
  const text = alt.replace(/[\r\n]+/g, ' ').replace(/([\\[\]])/g, '\\$1')
  return `![${text}](${src})`
}

/** The text with snippet put in place of the selection from start to
 * end, and where the caret goes: just after it. */
export function insertAt(
  text: string,
  start: number,
  end: number,
  snippet: string,
): { text: string; caret: number } {
  const a = Math.max(0, Math.min(start, text.length))
  const b = Math.max(a, Math.min(end, text.length))
  return { text: text.slice(0, a) + snippet + text.slice(b), caret: a + snippet.length }
}
