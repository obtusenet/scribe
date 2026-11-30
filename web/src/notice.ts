// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The notice under the top bar: what a publish or an unpublish is doing,
// and how it ended.
//
// A publish writes the page, rebuilds the whole site and runs the hooks,
// which can take a while, so the writer is told it has started, and then
// that it is done.  Success goes away by itself; a warning or a failure
// stays until it is dismissed, because it asks the writer to do
// something.  The message bar at the foot says the same, smaller.

import { ConflictError } from './api'

export type NoticeTone = 'busy' | 'ok' | 'warn' | 'error'

export interface Notice {
  tone: NoticeTone
  text: string
}

/** How long a success stays before it goes, in milliseconds. */
export const OK_FOR = 5000

/** What the button says while the request is out. */
export function busyLabel(publishing: boolean): string {
  return publishing ? 'Publishing…' : 'Unpublishing…'
}

/** The notice while the request is out. */
export function publishBusy(publishing: boolean): Notice {
  return {
    tone: 'busy',
    text: publishing
      ? 'Publishing: saving the page and rebuilding the site…'
      : 'Unpublishing: taking the page off the site and rebuilding it…',
  }
}

/** The notice when it is done.  A warning means it was done, but the site
 * could not be rebuilt or a post-* hook failed: the writer is told so. */
export function publishDone(publishing: boolean, warning?: string): Notice {
  if (warning) {
    return {
      tone: 'warn',
      text: `${publishing ? 'Published' : 'Unpublished'}, but: ${warning}`,
    }
  }
  return {
    tone: 'ok',
    text: publishing
      ? 'Published: the page is on the site.'
      : 'Unpublished: the page is off the site, and kept as a draft.',
  }
}

/** The notice when it was not done, with the reason the server gave. */
export function publishFailed(publishing: boolean, err: unknown): Notice {
  let why = err instanceof Error ? err.message : String(err)
  // fetch itself throws a TypeError when no answer came at all.
  if (err instanceof TypeError) why = 'the server could not be reached; check the connection and try again'
  if (err instanceof ConflictError) why = 'the page changed on the server; reload it, or overwrite with your copy, first'
  return { tone: 'error', text: `${publishing ? 'Not published' : 'Not unpublished'}: ${why}` }
}

let hideTimer: ReturnType<typeof setTimeout> | undefined

/** showNotice puts n in box, or empties and hides it for null.  A
 * success hides itself after OK_FOR; the rest stay until dismissed or
 * replaced.  A failure is announced at once to a screen reader. */
export function showNotice(box: HTMLElement, n: Notice | null, okFor = OK_FOR) {
  if (hideTimer !== undefined) {
    clearTimeout(hideTimer)
    hideTimer = undefined
  }
  const text = box.querySelector<HTMLElement>('.notice-text')!
  const close = box.querySelector<HTMLButtonElement>('.notice-close')!
  if (!n) {
    box.hidden = true
    text.textContent = ''
    delete box.dataset.tone
    return
  }
  box.setAttribute('aria-live', n.tone === 'error' || n.tone === 'warn' ? 'assertive' : 'polite')
  box.dataset.tone = n.tone
  text.textContent = n.text
  close.hidden = n.tone === 'busy'
  box.hidden = false
  if (n.tone === 'ok') hideTimer = setTimeout(() => showNotice(box, null), okFor)
}

/** setupNotice wires the dismiss button. */
export function setupNotice(box: HTMLElement) {
  box.querySelector<HTMLButtonElement>('.notice-close')!.addEventListener('click', () => showNotice(box, null))
}
