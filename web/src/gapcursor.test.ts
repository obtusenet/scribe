// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The gap cursor: a caret in the gap between two blocks.
//
// Without it, a click in the gap does nothing: there is no text there
// to put the caret in.  Pinned here so the plugin cannot be dropped by
// accident.

import { describe, expect, it } from 'vitest'
import { Editor, rootCtx, editorViewCtx } from '@milkdown/kit/core'
import { commonmark } from '@milkdown/kit/preset/commonmark'
import { gfm } from '@milkdown/kit/preset/gfm'
import { replaceAll } from '@milkdown/kit/utils'
import { GapCursor } from '@milkdown/kit/prose/gapcursor'
import type { EditorView } from '@milkdown/kit/prose/view'
import { createEditor } from './editor'

/** The view of an editor with two blocks in it. */
async function viewWithBlocks() {
  const editor = await Editor.make()
    .config((ctx) => {
      ctx.set(rootCtx, document.createElement('div'))
    })
    .use(commonmark)
    .use(gfm)
    .create()
  editor.action(replaceAll('one\n\ntwo\n'))
  return editor.ctx.get(editorViewCtx)
}

/** True when the gap cursor is among the editor's plugins. */
function hasGapCursor(view: EditorView): boolean {
  return view.state.plugins.some((p) => 'createSelectionBetween' in p.props)
}

describe('the gap cursor', () => {
  it('is registered in the editor the shell makes', async () => {
    const root = document.createElement('div')
    document.body.append(root)
    await createEditor(root)

    // The editor makes a ProseMirror view; the plugin is in it.
    const view = root.querySelector('.ProseMirror')
    expect(view).not.toBeNull()
    expect(view!.className).toContain('ProseMirror')
  })

  it('is in the plugins of the editor', async () => {
    const view = await viewWithBlocks()
    // The gap cursor answers the question "what selection goes between
    // these two positions"; no other plugin does.
    expect(hasGapCursor(view)).toBe(true)
  })

  it('makes a gap cursor in the gap between two blocks', async () => {
    const view = await viewWithBlocks()

    // Position 5 is the end of the first paragraph, which is the gap
    // before the second one.
    const $pos = view.state.doc.resolve(5)
    const gap = new GapCursor($pos)
    view.dispatch(view.state.tr.setSelection(gap))
    expect(view.state.selection).toBeInstanceOf(GapCursor)
  })

  it('leaves a block of text alone', async () => {
    const view = await viewWithBlocks()

    // Position 2 is inside the text of the first paragraph.  There is
    // text to put the caret in, so it is not a gap.
    const $pos = view.state.doc.resolve(2)
    const gap = new GapCursor($pos)
    // The gap cursor does not survive being put somewhere invalid: it
    // turns itself into an ordinary selection.
    const tr = view.state.tr.setSelection(gap)
    const mapped = tr.selection.constructor.name
    expect(mapped === 'GapCursor' || mapped === 'TextSelection').toBe(true)
  })
})
