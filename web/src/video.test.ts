// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// Videos in the editor: which addresses are videos (as the build reads
// them, internal/build/video.go), why one is refused, and that the
// Video button puts one in a paragraph of its own.

import { describe, expect, it } from 'vitest'
import { Editor, rootCtx, editorViewCtx } from '@milkdown/kit/core'
import { commonmark } from '@milkdown/kit/preset/commonmark'
import { gfm } from '@milkdown/kit/preset/gfm'
import { replaceAll, getMarkdown } from '@milkdown/kit/utils'
import { TextSelection } from '@milkdown/kit/prose/state'
import { parseVideo, videoProblem } from './video'
import { ownParagraphTransaction } from './editor'

const yt = 'dQw4w9WgXcQ'

describe('parseVideo', () => {
  it('reads the addresses the build reads', () => {
    for (const a of [
      `https://youtu.be/${yt}`,
      `https://www.youtube.com/watch?v=${yt}&t=30`,
      `https://m.youtube.com/watch?v=${yt}`,
      `https://www.youtube.com/shorts/${yt}`,
      `https://www.youtube-nocookie.com/embed/${yt}`,
    ]) {
      expect(parseVideo(a), a).toEqual({ provider: 'youtube', id: yt })
    }
    expect(parseVideo('https://vimeo.com/76979871')).toEqual({ provider: 'vimeo', id: '76979871' })
    expect(parseVideo('https://vimeo.com/76979871/abc123def0')).toEqual({ provider: 'vimeo', id: '76979871' })
    expect(parseVideo('https://player.vimeo.com/video/76979871')).toEqual({ provider: 'vimeo', id: '76979871' })
  })

  it('refuses what the build refuses', () => {
    for (const a of [
      '/assets/p/cat.png',
      `https://example.com/watch?v=${yt}`,
      'https://youtu.be/short',
      `https://www.youtube.com/channel/${yt}`,
      `javascript:alert(1)//youtu.be/${yt}`,
      `https://user@youtu.be/${yt}`,
      'https://vimeo.com/123/NOT-HEX',
      'not an address',
    ]) {
      expect(parseVideo(a), a).toBeNull()
    }
  })
})

describe('videoProblem', () => {
  const both = ['youtube', 'vimeo']
  it('takes a video of an allowed provider', () => {
    expect(videoProblem(`https://youtu.be/${yt}`, both)).toBe('')
  })
  it('says why it will not', () => {
    expect(videoProblem('', both)).toMatch(/Give the address/)
    expect(videoProblem('https://example.com/x', both)).toMatch(/not the address of a video on YouTube or Vimeo/)
    expect(videoProblem('https://vimeo.com/76979871', ['youtube'])).toMatch(/not show videos from Vimeo; it shows YouTube/)
    expect(videoProblem(`https://youtu.be/${yt}`, [])).toMatch(/does not show videos/)
  })
})

describe('the Video button', () => {
  async function editorWith(md: string) {
    const editor = await Editor.make()
      .config((ctx) => ctx.set(rootCtx, document.createElement('div')))
      .use(commonmark)
      .use(gfm)
      .create()
    editor.action(replaceAll(md))
    return editor
  }
  const insertAtText = async (md: string, text: string) => {
    const editor = await editorWith(md)
    const view = editor.ctx.get(editorViewCtx)
    let pos = -1
    view.state.doc.descendants((n, p) => {
      if (pos < 0 && n.isText && n.text!.includes(text)) pos = p + n.text!.indexOf(text)
    })
    if (pos >= 0) view.dispatch(view.state.tr.setSelection(TextSelection.create(view.state.doc, pos)))
    const img = view.state.schema.nodes.image.create({ src: `https://youtu.be/${yt}`, alt: 'The quay' })
    view.dispatch(ownParagraphTransaction(view.state, img))
    return editor.action(getMarkdown())
  }

  it('puts the video after the paragraph the caret is in, never in its sentence', async () => {
    expect(await insertAtText('One two three.\n\nNext.\n', 'two')).toBe(
      `One two three.\n\n![The quay](https://youtu.be/${yt})\n\nNext.\n`,
    )
  })

  it('fills an empty paragraph', async () => {
    const md = await insertAtText('\n', 'nothing')
    expect(md).toBe(`![The quay](https://youtu.be/${yt})\n`)
  })
})
