// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// Where the caret lands on a new page.
//
// A new page has to be typed at once, so the caret has to be at the
// start of it.  Milkdown's replaceAll gives no promise about that, so
// the selection is worked out here and pinned by this test.

import { describe, expect, it } from 'vitest'
import { Editor, rootCtx, editorViewCtx } from '@milkdown/kit/core'
import { commonmark } from '@milkdown/kit/preset/commonmark'
import { gfm } from '@milkdown/kit/preset/gfm'
import { replaceAll } from '@milkdown/kit/utils'
import { selectionAtStart } from './editor'

async function editorWith(md: string) {
  const editor = await Editor.make()
    .config((ctx) => {
      ctx.set(rootCtx, document.createElement('div'))
    })
    .use(commonmark)
    .use(gfm)
    .create()

  editor.action(replaceAll(md))
  return editor
}

describe('the caret at the start of a page', () => {
  it('lands on the first line of an empty page', async () => {
    const editor = await editorWith('')
    const view = editor.ctx.get(editorViewCtx)

    const sel = selectionAtStart(view.state.doc)
    const $from = sel.$from

    // The first block, at its start.
    expect($from.parentOffset).toBe(0)
    expect($from.depth).toBe(1)
    expect($from.parent.type.name).toBe('paragraph')
  })

  it('lands before the first character of a page with text', async () => {
    const editor = await editorWith('Hello there.\n')
    const view = editor.ctx.get(editorViewCtx)

    const sel = selectionAtStart(view.state.doc)
    expect(sel.$from.parentOffset).toBe(0)
    expect(sel.$from.parent.textContent).toBe('Hello there.')
  })

  it('lands before a heading, not inside it', async () => {
    const editor = await editorWith('# A heading\n')
    const view = editor.ctx.get(editorViewCtx)

    const sel = selectionAtStart(view.state.doc)
    expect(sel.$from.parentOffset).toBe(0)
    expect(sel.$from.parent.type.name).toBe('heading')
  })

  it('is a valid selection for the document', async () => {
    const editor = await editorWith('one\n\ntwo\n')
    const view = editor.ctx.get(editorViewCtx)

    const sel = selectionAtStart(view.state.doc)
    // It has to be a selection the editor can actually take.
    expect(sel.empty).toBe(true)
    expect(view.state.tr.setSelection(sel).selection.from).toBe(
      sel.from,
    )
  })
})
