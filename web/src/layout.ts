// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The geometry of the editor shell: how wide the page list is, and the
// zoom of the page.
//
// The rules live here, apart from the DOM, so they can be pinned by
// tests (see layout.test.ts).  The wiring below is what actually moves
// the DOM around.
//
// The two settings are remembered in the browser, not on the server:
// they are how this person likes their editor, not part of the content.

const SIDEBAR_KEY = 'scribe.sidebarWidth'
const ZOOM_KEY = 'scribe.zoom'

/** The page list is never so narrow that the titles cannot be read, nor
 * so wide that the editor has no room left. */
export const SIDEBAR_MIN = 170
export const SIDEBAR_MAX = 520
export const SIDEBAR_DEFAULT = 260

/** The zoom steps.  The last one is twice the normal size. */
export const ZOOM_LEVELS = [1, 1.15, 1.3, 1.5, 1.75, 2]

/** Keep a width within the range the layout can take. */
export function clampSidebarWidth(px: number): number {
  if (!Number.isFinite(px)) return SIDEBAR_DEFAULT
  return Math.min(SIDEBAR_MAX, Math.max(SIDEBAR_MIN, Math.round(px)))
}

/** The zoom level nearest to a given factor, always one of the steps. */
export function nearestZoom(factor: number): number {
  if (!Number.isFinite(factor)) return 1
  let best = ZOOM_LEVELS[0]
  for (const level of ZOOM_LEVELS) {
    if (Math.abs(level - factor) < Math.abs(best - factor)) best = level
  }
  return best
}

/** The zoom one step up (dir 1) or down (dir -1) from the current one.
 * The ends of the scale hold: there is nothing past them. */
export function nextZoom(current: number, dir: 1 | -1): number {
  const index = ZOOM_LEVELS.indexOf(nearestZoom(current))
  const next = Math.min(ZOOM_LEVELS.length - 1, Math.max(0, index + dir))
  return ZOOM_LEVELS[next]
}

/** How the zoom is shown to the person editing. */
export function zoomLabel(factor: number): string {
  return `${Math.round(factor * 100)}%`
}

/** Read a number the browser remembers, falling back when it is absent
 * or unusable. */
export function loadNumber(key: string, fallback: number): number {
  try {
    const raw = window.localStorage.getItem(key)
    if (raw === null) return fallback
    const value = Number(raw)
    return Number.isFinite(value) ? value : fallback
  } catch {
    // No localStorage (private mode, or a browser that refuses it).
    return fallback
  }
}

/** Remember a number in the browser.  Failing to do so is not an error:
 * the setting simply does not survive a reload. */
export function saveNumber(key: string, value: number): void {
  try {
    window.localStorage.setItem(key, String(value))
  } catch {
    // Ignored on purpose.
  }
}

/** Where the divider between the page list and the editor is, in
 * pixels from the left of the window. */
function dividerAt(handle: HTMLElement): number {
  const rect = handle.getBoundingClientRect()
  // The divider sits in the middle of the handle.
  return rect.left + rect.width / 2
}

/** Make the page list as wide as the person wants it, and let them drag
 * the divider between it and the editor to change their mind.
 *
 * The width is kept in a CSS variable, so the grid follows it. */
export function setupSidebarResize(
  layout: HTMLElement,
  sidebar: HTMLElement,
  handle: HTMLElement,
): void {
  let width = clampSidebarWidth(loadNumber(SIDEBAR_KEY, SIDEBAR_DEFAULT))

  const apply = (next: number) => {
    width = clampSidebarWidth(next)
    layout.style.setProperty('--sidebar-width', `${width}px`)
    handle.setAttribute('aria-valuenow', String(width))
    return width
  }

  apply(width)

  // The range the divider can travel, for the screen reader.
  handle.setAttribute('aria-valuemin', String(SIDEBAR_MIN))
  handle.setAttribute('aria-valuemax', String(SIDEBAR_MAX))

  handle.addEventListener('pointerdown', (event) => {
    event.preventDefault()
    handle.classList.add('dragging')
    // Where the pointer took hold of the divider, so that the divider
    // does not jump to the pointer when the drag starts.
    const offset = dividerAt(handle) - event.clientX

    const move = (moveEvent: PointerEvent) => {
      const left = sidebar.getBoundingClientRect().left
      apply(moveEvent.clientX + offset - left)
    }

    const stop = () => {
      handle.classList.remove('dragging')
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', stop)
      window.removeEventListener('pointercancel', stop)
      saveNumber(SIDEBAR_KEY, width)
    }

    // The listeners are on the window, so the drag keeps going when the
    // pointer leaves the divider.
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', stop)
    window.addEventListener('pointercancel', stop)
  })

  // The divider is reachable with the keyboard too: arrow keys widen and
  // narrow the page list.
  handle.addEventListener('keydown', (event) => {
    const step = event.shiftKey ? 40 : 12
    if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return
    event.preventDefault()
    const next = apply(width + (event.key === 'ArrowRight' ? step : -step))
    saveNumber(SIDEBAR_KEY, next)
  })

  // Double click puts the width back where it started.
  handle.addEventListener('dblclick', () => {
    apply(SIDEBAR_DEFAULT)
    saveNumber(SIDEBAR_KEY, SIDEBAR_DEFAULT)
  })
}

/** Zoom the page in and out.
 *
 * The zoom is a CSS variable on the editor: the text on the page grows
 * with it, and the margins to the left and right of the page shrink, so
 * a zoomed-in page uses the width it has. */
export function setupZoom(
  editor: HTMLElement,
  controls: {
    out: HTMLButtonElement
    in: HTMLButtonElement
    label: HTMLElement
  },
): void {
  let zoom = nearestZoom(loadNumber(ZOOM_KEY, 1))

  const apply = (factor: number) => {
    zoom = factor
    editor.style.setProperty('--zoom', String(factor))
    controls.label.textContent = zoomLabel(factor)
    saveNumber(ZOOM_KEY, factor)
  }

  apply(zoom)

  controls.out.addEventListener('click', () => apply(nextZoom(zoom, -1)))
  controls.in.addEventListener('click', () => apply(nextZoom(zoom, 1)))
}
