// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// Loading a document into the editor.
//
// A load is not an edit: the editor must not report it as a change,
// must not report an edit to the page it replaced once that page is
// gone, and must not let undo step back into that page.  Milkdown's
// listener reports changes after a 200 ms pause, so the tests wait
// past it.

import { describe, expect, it } from 'vitest'
import { createEditor } from './editor'

const settle = () => new Promise((r) => setTimeout(r, 400))

async function make() {
  const root = document.createElement('div')
  document.body.append(root)
  const changes: string[] = []
  const editor = await createEditor(root, (md) => changes.push(md))
  return { root, editor, changes }
}

function pressUndo(root: HTMLElement) {
  const view = root.querySelector('.ProseMirror') as HTMLElement
  view.dispatchEvent(new KeyboardEvent('keydown', { key: 'z', ctrlKey: true, bubbles: true }))
}

describe('loading a document', () => {
  it('is not reported as a change', async () => {
    const { editor, changes } = await make()
    editor.load('First page.\n')
    await settle()
    expect(changes).toEqual([])
    await editor.destroy()
  })

  it('returns the markdown the editor holds', async () => {
    const { editor } = await make()
    const held = editor.load('- one\n- two\n')
    expect(held).toBe(editor.getMarkdown())
    await editor.destroy()
  })

  it('drops a change to the page it replaced', async () => {
    const { editor, changes } = await make()
    editor.load('Old page.\n')
    editor.insertImage('/assets/old/x.png', 'x')
    // The edit is still waiting out the pause when the next page loads.
    editor.load('New page.\n')
    await settle()
    expect(changes).toEqual([])
    expect(editor.getMarkdown()).toContain('New page.')
    await editor.destroy()
  })

  it('still reports an edit made after it', async () => {
    const { editor, changes } = await make()
    editor.load('Page.\n')
    editor.insertImage('/assets/p/x.png', 'x')
    await settle()
    expect(changes.length).toBe(1)
    expect(changes[0]).toContain('/assets/p/x.png')
    await editor.destroy()
  })

  it('cannot be undone into the page before it', async () => {
    const { root, editor } = await make()
    editor.load('Old page.\n')
    editor.insertImage('/assets/old/x.png', 'x')
    await settle()
    editor.load('New page.\n')
    const loaded = editor.getMarkdown()
    pressUndo(root)
    expect(editor.getMarkdown()).toBe(loaded)
    await editor.destroy()
  })
})
