// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// An image's alt text: clicking an image selects it and asks for its
// description, which is written into the Markdown as ![alt](src).

import { beforeAll, describe, expect, it } from 'vitest'
import { Editor, rootCtx, editorViewCtx } from '@milkdown/kit/core'
import { commonmark } from '@milkdown/kit/preset/commonmark'
import { gfm } from '@milkdown/kit/preset/gfm'
import { replaceAll, getMarkdown } from '@milkdown/kit/utils'
import { NodeSelection, TextSelection } from '@milkdown/kit/prose/state'
import { imageAltTransaction, selectedImage } from './editor'
import { showPrompt } from './dialog'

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

function selectImage(editor: Awaited<ReturnType<typeof editorWith>>) {
  const view = editor.ctx.get(editorViewCtx)
  let pos = -1
  view.state.doc.descendants((node, p) => {
    if (pos < 0 && node.type.name === 'image') pos = p
  })
  view.dispatch(view.state.tr.setSelection(NodeSelection.create(view.state.doc, pos)))
  return view
}

describe('the alt text of an image', () => {
  it('is set on the selected image, and saved in the Markdown', async () => {
    const editor = await editorWith('Before ![IMG_2041.jpg](/assets/p/a.jpg) after.\n')
    const view = selectImage(editor)
    expect(String(selectedImage(view.state)!.node.attrs.alt)).toBe('IMG_2041.jpg')
    view.dispatch(imageAltTransaction(view.state, 'A heron on\na post')!)
    expect(editor.action(getMarkdown())).toBe('Before ![A heron on a post](/assets/p/a.jpg) after.\n')
    // The image stays selected, so it can be changed again.
    expect(selectedImage(view.state)).not.toBeNull()
  })

  it('can be emptied, for an image that is only decoration', async () => {
    const editor = await editorWith('![old](/assets/p/a.jpg)\n')
    const view = selectImage(editor)
    view.dispatch(imageAltTransaction(view.state, '')!)
    expect(editor.action(getMarkdown())).toBe('![](/assets/p/a.jpg)\n')
  })

  it('is not set when no image is selected', async () => {
    const editor = await editorWith('Just text.\n')
    const view = editor.ctx.get(editorViewCtx)
    view.dispatch(view.state.tr.setSelection(TextSelection.create(view.state.doc, 2)))
    expect(imageAltTransaction(view.state, 'x')).toBeNull()
  })
})

describe('the prompt', () => {
  // jsdom has no showModal or close: enough of them to answer.
  beforeAll(() => {
    const proto = HTMLDialogElement.prototype as HTMLDialogElement & Record<string, unknown>
    proto.showModal = function (this: HTMLDialogElement) {
      this.open = true
    }
    proto.close = function (this: HTMLDialogElement, value?: string) {
      this.returnValue = value ?? ''
      this.open = false
      this.dispatchEvent(new Event('close'))
    }
  })

  const answer = async (allowEmpty: boolean, how: 'ok' | 'enter' | 'cancel', value: string) => {
    const p = showPrompt({ title: 't', label: 'l', value: 'start', allowEmpty })
    const dlg = document.querySelector('dialog')!
    const input = dlg.querySelector('input')!
    input.value = value
    if (how === 'enter') input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }))
    else [...dlg.querySelectorAll('button')].find((b) => b.textContent === (how === 'ok' ? 'OK' : 'Cancel'))!.click()
    return p
  }

  it('answers with the value, on OK or Enter', async () => {
    expect(await answer(false, 'ok', 'a')).toBe('a')
    expect(await answer(false, 'enter', 'b')).toBe('b')
  })

  it('takes an empty answer only when allowed', async () => {
    expect(await answer(false, 'ok', '')).toBeNull()
    expect(await answer(true, 'ok', '')).toBe('')
  })

  it('answers null on Cancel, whatever is typed', async () => {
    expect(await answer(true, 'cancel', 'typed')).toBeNull()
  })
})
