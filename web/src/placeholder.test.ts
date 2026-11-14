// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The rule for when a page counts as empty, and so when the
// placeholder is shown.  Pinned here so the CSS and the plugin cannot
// drift from it.

import { describe, expect, it } from 'vitest'
import { Editor, rootCtx, editorViewCtx } from '@milkdown/kit/core'
import { commonmark } from '@milkdown/kit/preset/commonmark'
import { gfm } from '@milkdown/kit/preset/gfm'
import { replaceAll } from '@milkdown/kit/utils'
import type { EditorState } from '@milkdown/kit/prose/state'
import { DecorationSet } from '@milkdown/kit/prose/view'
import { EMPTY_CLASS, isEmptyDoc, placeholderPlugin } from './placeholder'

async function editorWith(md: string) {
  const editor = await Editor.make()
    .config((ctx) => {
      ctx.set(rootCtx, document.createElement('div'))
    })
    .use(commonmark)
    .use(gfm)
    .use(placeholderPlugin)
    .create()

  editor.action(replaceAll(md))
  return editor
}

/** The state of the editor, after the markdown has been put in it. */
async function stateWith(md: string): Promise<EditorState> {
  const editor = await editorWith(md)
  return editor.ctx.get(editorViewCtx).state
}

/** The decorations the placeholder plugin puts on the document. */
function placeholderDecorations(state: EditorState) {
  const plugin = placeholderPlugin.plugin()
  const props = plugin.props.decorations
  if (!props) return []
  const set = props.call(plugin, state)
  // The prop may answer with a set of decorations or with a plain
  // list; only the set can be searched.
  if (!(set instanceof DecorationSet)) return []
  return set.find()
}

/** The class the paragraph of an empty page carries in the DOM. */
async function classOfEmptyPage(md: string): Promise<string[]> {
  const editor = await editorWith(md)
  const view = editor.ctx.get(editorViewCtx)
  const root = view.dom.parentElement
  if (!root) return []
  return [...root.querySelectorAll('p')].map((p) => p.className)
}

describe('when a page is empty', () => {
  it('is empty when it has one empty paragraph', async () => {
    const state = await stateWith('')
    expect(isEmptyDoc(state.doc)).toBe(true)
  })

  it('is not empty when it has text', async () => {
    const state = await stateWith('Hello.\n')
    expect(isEmptyDoc(state.doc)).toBe(false)
  })

  it('is not empty when it has more than one paragraph', async () => {
    const state = await stateWith('\n\nHello.\n')
    expect(isEmptyDoc(state.doc)).toBe(false)
  })

  it('is not empty when it has a heading', async () => {
    const state = await stateWith('# A heading\n')
    expect(isEmptyDoc(state.doc)).toBe(false)
  })
})

describe('the placeholder on the page', () => {
  it('marks an empty page', async () => {
    const state = await stateWith('')
    const decorations = placeholderDecorations(state)
    expect(decorations.length).toBe(1)
  })

  it('does not mark a page with text on it', async () => {
    const state = await stateWith('Hello.\n')
    expect(placeholderDecorations(state).length).toBe(0)
  })

  it('puts the class on the paragraph of an empty page', async () => {
    // The class the CSS draws the placeholder with.
    const classes = await classOfEmptyPage('')
    expect(classes).toEqual([EMPTY_CLASS])
  })

  it('puts no class on a page with text on it', async () => {
    const classes = await classOfEmptyPage('Hello.\n')
    expect(classes).toEqual([''])
  })

  it('names the class the CSS draws it with', () => {
    expect(EMPTY_CLASS).toBe('is-empty')
  })
})
