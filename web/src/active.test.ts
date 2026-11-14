// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The toolbar's active state tells the user which block or mark the caret
// is in. Getting it wrong means the editor shows the wrong mode, so the
// detection is pinned here — against the production function, not a copy.

import { describe, expect, it } from 'vitest'
import { Editor, rootCtx, editorViewCtx } from '@milkdown/kit/core'
import { commonmark } from '@milkdown/kit/preset/commonmark'
import { gfm } from '@milkdown/kit/preset/gfm'
import { listener } from '@milkdown/kit/plugin/listener'
import { TextSelection } from '@milkdown/prose/state'
import { replaceAll } from '@milkdown/kit/utils'
import { activeCommands } from './editor'

async function editorWith(md: string) {
  const editor = await Editor.make()
    .config((ctx) => {
      ctx.set(rootCtx, document.createElement('div'))
    })
    .use(commonmark)
    .use(gfm)
    .use(listener)
    .create()

  editor.action(replaceAll(md))
  return editor
}

/** Put the caret in the text node containing `needle`, then report the
 * toolbar commands that apply there. */
function commandsAt(editor: Editor, needle: string): Set<string> {
  const view = editor.ctx.get(editorViewCtx)
  const state = view.state
  let target = -1
  state.doc.descendants((node, pos) => {
    if (target < 0 && node.isText && node.text?.includes(needle)) {
      target = pos + 1
    }
    return target < 0
  })
  if (target < 0) throw new Error(`no text node containing ${needle}`)
  const tr = state.tr.setSelection(TextSelection.near(state.doc.resolve(target)))
  view.dispatch(tr)
  return new Set(activeCommands(editor.ctx) as Set<string>)
}

describe('toolbar active state', () => {
  it('reports a paragraph in a plain line', async () => {
    const editor = await editorWith('Just text.\n')
    expect(commandsAt(editor, 'Just text')).toContain('paragraph')
  })

  it('reports the heading level at the caret', async () => {
    const editor = await editorWith('## A heading\n')
    const commands = commandsAt(editor, 'A heading')
    expect(commands).toContain('h2')
    expect(commands).not.toContain('h1')
    expect(commands).not.toContain('paragraph')
  })

  it('reports a blockquote', async () => {
    const editor = await editorWith('> quoted line\n')
    const commands = commandsAt(editor, 'quoted line')
    expect(commands).toContain('blockquote')
    expect(commands).not.toContain('paragraph')
  })

  it('reports a code block', async () => {
    const editor = await editorWith('```\nsome code\n```\n')
    const commands = commandsAt(editor, 'some code')
    expect(commands).toContain('codeBlock')
    expect(commands).not.toContain('paragraph')
  })

  it('reports a bullet list', async () => {
    const editor = await editorWith('* one\n* two\n')
    const commands = commandsAt(editor, 'one')
    expect(commands).toContain('bulletList')
    expect(commands).not.toContain('orderedList')
    // The paragraph inside the list item is not the mode: the list is.
    expect(commands).not.toContain('paragraph')
  })

  it('reports an ordered list', async () => {
    const editor = await editorWith('1. one\n2. two\n')
    const commands = commandsAt(editor, 'one')
    expect(commands).toContain('orderedList')
    expect(commands).not.toContain('bulletList')
  })

  it('reports inline marks at the caret', async () => {
    const editor = await editorWith('Some **bold** and *italic* text.\n')
    expect(commandsAt(editor, 'bold')).toContain('bold')
    expect(commandsAt(editor, 'italic')).toContain('italic')
    expect(commandsAt(editor, 'Some')).not.toContain('bold')
  })

  it('reports strikethrough', async () => {
    const editor = await editorWith('~~gone~~ text.\n')
    expect(commandsAt(editor, 'gone')).toContain('strike')
  })
})
