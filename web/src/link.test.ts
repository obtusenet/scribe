// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The link button.
//
// A word is highlighted, the button is pressed and an address typed:
// the word has to become a link, and the link has to be in the saved
// Markdown.  Milkdown's own updateLinkCommand only changes a link that
// is already there, so on plain text it did nothing and the address was
// lost; these tests pin what the button does instead.

import { describe, expect, it } from 'vitest'
import { Editor, rootCtx, editorViewCtx } from '@milkdown/kit/core'
import { commonmark, linkSchema } from '@milkdown/kit/preset/commonmark'
import { gfm } from '@milkdown/kit/preset/gfm'
import { replaceAll, getMarkdown } from '@milkdown/kit/utils'
import { TextSelection } from '@milkdown/kit/prose/state'
import { linkRange, linkTransaction } from './editor'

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

type Ed = Awaited<ReturnType<typeof editorWith>>

/** Select the first occurrence of text, or put the caret at its start
 * (or, with at, that many characters into it). */
function select(editor: Ed, text: string, caret = false, at = 0) {
  const view = editor.ctx.get(editorViewCtx)
  let pos = -1
  view.state.doc.descendants((node, p) => {
    if (pos < 0 && node.isText && node.text!.includes(text)) pos = p + node.text!.indexOf(text)
  })
  if (pos < 0) throw new Error(`no ${text} in the document`)
  const sel = caret
    ? TextSelection.create(view.state.doc, pos + at)
    : TextSelection.create(view.state.doc, pos, pos + text.length)
  view.dispatch(view.state.tr.setSelection(sel))
}

function link(editor: Ed, href: string): boolean {
  const view = editor.ctx.get(editorViewCtx)
  const tr = linkTransaction(view.state, linkSchema.type(editor.ctx), href)
  if (tr) view.dispatch(tr)
  return tr !== null
}

function href(editor: Ed): string {
  const view = editor.ctx.get(editorViewCtx)
  return linkRange(view.state, linkSchema.type(editor.ctx))?.href ?? ''
}

const md = (editor: Ed) => editor.action(getMarkdown())

describe('the link button', () => {
  it('links a highlighted word, and the link is in the Markdown', async () => {
    const editor = await editorWith('Read the manual today.\n')
    select(editor, 'manual')
    expect(link(editor, 'https://example.com/man')).toBe(true)
    expect(md(editor)).toBe('Read the [manual](https://example.com/man) today.\n')
  })

  it('changes the link the caret is in, without selecting it', async () => {
    const editor = await editorWith('Read the [manual](https://old.example) today.\n')
    select(editor, 'manual', true, 3)
    expect(href(editor)).toBe('https://old.example')
    link(editor, 'https://new.example')
    expect(md(editor)).toBe('Read the [manual](https://new.example) today.\n')
  })

  it('finds the link with the caret at either end of it', async () => {
    const editor = await editorWith('Read the [manual](https://a.example) today.\n')
    select(editor, 'manual', true, 0)
    expect(href(editor)).toBe('https://a.example')
    select(editor, 'manual', true, 6)
    expect(href(editor)).toBe('https://a.example')
  })

  it('removes the link with an empty address', async () => {
    const editor = await editorWith('Read the [manual](https://a.example) today.\n')
    select(editor, 'manual', true, 2)
    link(editor, '')
    expect(md(editor)).toBe('Read the manual today.\n')
  })

  it('does nothing with an empty address on plain text', async () => {
    const editor = await editorWith('Read the manual today.\n')
    select(editor, 'manual')
    expect(link(editor, '')).toBe(false)
    expect(md(editor)).toBe('Read the manual today.\n')
  })

  it('inserts the address as its own link with nothing selected', async () => {
    const editor = await editorWith('See: \n')
    select(editor, 'See:', true, 4)
    link(editor, 'https://example.com')
    // A link whose text is its address is written as an autolink.
    expect(md(editor)).toContain('<https://example.com>')
  })

  it('has no address where there is no link', async () => {
    const editor = await editorWith('Read the manual today.\n')
    select(editor, 'manual', true, 2)
    expect(href(editor)).toBe('')
  })
})
