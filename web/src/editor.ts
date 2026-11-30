// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// Thin wrapper around a Milkdown editor instance. Everything the app shell
// needs is exposed here: load markdown, read markdown, run toolbar commands.
//
// Markdown normalization: Milkdown's serializer emits a canonical form
// (`*` bullets, `***` thematic breaks, `| - | - |` table delimiters) that
// differs cosmetically from hand-written markdown but is idempotent and
// semantically identical. src/roundtrip.test.ts pins that behaviour, and
// internal/build renders the same canonical output with goldmark.

import { Editor, rootCtx, editorStateCtx, editorViewCtx } from '@milkdown/kit/core'
import { commonmark } from '@milkdown/kit/preset/commonmark'
import { gfm } from '@milkdown/kit/preset/gfm'
import { listener, listenerCtx } from '@milkdown/kit/plugin/listener'
import { history } from '@milkdown/kit/plugin/history'
import { gapCursorPlugin } from '@milkdown/kit/plugin/cursor'
import { getMarkdown, replaceAll, callCommand, $prose } from '@milkdown/kit/utils'
import { Selection, Plugin, NodeSelection } from '@milkdown/kit/prose/state'
import type { EditorState, Transaction } from '@milkdown/kit/prose/state'
import type { Node as ProseMirrorNode, MarkType } from '@milkdown/kit/prose/model'
import type { NodeView } from '@milkdown/kit/prose/view'
import { placeholderPlugin } from './placeholder'
import { parseVideo, providerName } from './video'
import { assetURL, basePath } from './base'
import {
  toggleStrongCommand,
  toggleEmphasisCommand,
  toggleInlineCodeCommand,
  toggleLinkCommand,
  linkSchema,
  wrapInHeadingCommand,
  turnIntoTextCommand,
  wrapInBulletListCommand,
  wrapInOrderedListCommand,
  wrapInBlockquoteCommand,
  createCodeBlockCommand,
  insertHrCommand,
  insertImageCommand,
} from '@milkdown/kit/preset/commonmark'
import { toggleStrikethroughCommand } from '@milkdown/kit/preset/gfm'
import type { $Command } from '@milkdown/utils'
import type { Ctx } from '@milkdown/ctx'

// A page's images are stored with site paths (/assets/<slug>/<file>),
// because the published site is served at its own root.  In the editor
// they have to load from wherever the editor is mounted, so the node
// view resolves the src for display only; the node attr, and therefore
// the markdown that is saved, keeps the site path.
//
// An image whose address is a video is shown as a card instead
// (video.ts): what it is and where from, with nothing loaded from the
// provider.
class AssetImageNodeView implements NodeView {
  dom: HTMLElement
  private isVideo: boolean

  constructor(node: ProseMirrorNode) {
    this.isVideo = parseVideo(String(node.attrs.src ?? '')) !== null
    this.dom = this.isVideo ? videoCard() : document.createElement('img')
    this.render(node)
  }

  private render(node: ProseMirrorNode): void {
    const src = String(node.attrs.src ?? '')
    const alt = String(node.attrs.alt ?? '')
    if (this.isVideo) {
      const v = parseVideo(src)!
      this.dom.querySelector('.video-card-title')!.textContent = alt || 'Untitled video'
      this.dom.querySelector('.video-card-from')!.textContent = `Video on ${providerName(v.provider)}`
      this.dom.querySelector('.video-card-address')!.textContent = src
      this.dom.setAttribute('aria-label', `Video on ${providerName(v.provider)}: ${alt || 'untitled'}`)
      return
    }
    const img = this.dom as HTMLImageElement
    img.src = assetURL(src)
    img.alt = alt
    const title = node.attrs.title
    if (title) img.title = String(title)
    else img.removeAttribute('title')
  }

  update(node: ProseMirrorNode): boolean {
    if (node.type.name !== 'image') return false
    // An image that became a video, or the other way round, is drawn
    // again from the start.
    if ((parseVideo(String(node.attrs.src ?? '')) !== null) !== this.isVideo) return false
    this.render(node)
    return true
  }
}

/** The card a video is shown as in the editor. */
function videoCard(): HTMLElement {
  const card = document.createElement('span')
  card.className = 'video-card'
  card.setAttribute('role', 'img')
  card.contentEditable = 'false'
  for (const part of ['from', 'title', 'address']) {
    const s = document.createElement('span')
    s.className = `video-card-${part}`
    card.append(s)
  }
  return card
}

// Pasted HTML carries the resolved src.  Strip the mount point back off,
// so a copied image cannot put an editor path into the markdown.
function unprefixAssets(html: string): string {
  const base = basePath()
  if (!base) return html
  return html.split(`src="${base}/assets/`).join('src="/assets/')
}

const assetImagePlugin = $prose(
  () =>
    new Plugin({
      props: {
        nodeViews: {
          image: (node) => new AssetImageNodeView(node),
        },
        transformPastedHTML: unprefixAssets,
      },
    }),
)

export type ToolbarCommand =
  | 'bold'
  | 'italic'
  | 'strike'
  | 'code'
  | 'h1'
  | 'h2'
  | 'h3'
  | 'h4'
  | 'paragraph'
  | 'bulletList'
  | 'orderedList'
  | 'blockquote'
  | 'codeBlock'
  | 'hr'
  | 'link'
  | 'unlink'
  | 'image'
  | 'video'

export interface EditorHandle {
  /** Replace the document with the given markdown. */
  setMarkdown(md: string): void
  /** Load a document: replace the content without reporting a change,
   * with an empty undo history, and return the canonical markdown the
   * editor now holds. */
  load(md: string): string
  /** Current markdown (canonical form). */
  getMarkdown(): string
  /** Run a toolbar command. */
  run(cmd: ToolbarCommand): void
  /** Link the selection to href, or change the link the caret is in;
   * an empty href removes the link.  With nothing selected and no link
   * at the caret, the address is inserted as its own link text. */
  setLink(href: string): void
  /** The address of the link at the selection, or '' when there is none. */
  getLink(): string
  /** Insert an image at the current selection. */
  insertImage(src: string, alt?: string): void
  /** Insert a video, an image with the video's address, in a paragraph
   * of its own: alone in its paragraph it is a player on the site, in a
   * sentence only a link. */
  insertVideo(src: string, title: string): void
  /** Called when an image is clicked, with its alt text: the image is
   * selected, so setImageAlt changes that one. */
  onImageClick(fn: (alt: string, src: string) => void): void
  /** Set the alt text of the selected image.  False when no image is
   * selected. */
  setImageAlt(alt: string): boolean
  /** Destroy the editor instance. */
  destroy(): Promise<void>
  /** Called whenever the document changes. */
  onChange(fn: (markdown: string) => void): void
  /** The toolbar commands that are active at the caret right now. */
  getActiveCommands(): Set<ToolbarCommand>
  /** Called whenever the caret moves or the document changes. */
  onSelectionChange(fn: (commands: Set<ToolbarCommand>) => void): void
  /** Put the caret at the very start of the document and focus the
   * editor, so the next keystroke lands there. */
  focusStart(): void
}

/** The selection that puts the caret at the very start of a document,
 * on its first line.
 *
 * The document always has at least one block, so the start of the
 * first one is the first position inside it.  An empty document is one
 * empty paragraph, so this lands in it: the person can type at once. */
export function selectionAtStart(doc: ProseMirrorNode): Selection {
  return Selection.near(doc.resolve(Math.min(1, doc.content.size)))
}

/** Work out which toolbar commands apply at the current caret position. */
export function activeCommands(ctx: Ctx): Set<ToolbarCommand> {
  const out = new Set<ToolbarCommand>()
  const state = ctx.get(editorStateCtx)
  const { $from } = state.selection

  // Inline marks: prefer storedMarks (what the user just toggled) over the
  // marks of the node the caret sits in.
  const marks = state.storedMarks ?? $from.marks()
  for (const mark of marks) {
    switch (mark.type.name) {
      case 'strong':
        out.add('bold')
        break
      case 'emphasis':
        out.add('italic')
        break
      case 'strike_through':
        out.add('strike')
        break
      case 'inlineCode':
        out.add('code')
        break
      case 'link':
        out.add('link')
        break
    }
  }

  // The block the caret is in. The direct parent is not enough: a
  // blockquote contains a paragraph, and a list item contains a paragraph,
  // so the direct parent of the caret inside a quote is "paragraph". Walk
  // out to the nearest block container instead.
  const parent = $from.parent
  let inContainer = false
  for (let depth = $from.depth; depth > 0; depth--) {
    const name = $from.node(depth).type.name
    if (name === 'code_block') {
      out.add('codeBlock')
      inContainer = true
      break
    }
    if (name === 'blockquote') {
      out.add('blockquote')
      inContainer = true
      break
    }
    if (name === 'bullet_list') {
      out.add('bulletList')
      inContainer = true
      break
    }
    if (name === 'ordered_list') {
      out.add('orderedList')
      inContainer = true
      break
    }
  }

  // The paragraph/heading state only applies when the caret is not inside
  // a list or quote — otherwise both buttons would light up.
  if (parent.type.name === 'heading') {
    const level = Number(parent.attrs.level ?? 1)
    if (level >= 1 && level <= 4) out.add(`h${level}` as ToolbarCommand)
  } else if (parent.type.name === 'paragraph' && !inContainer) {
    out.add('paragraph')
  }
  return out
}

/** Where the link the selection is in, or covers, begins and ends.
 *
 * A selection over text is its own range.  A caret is in a link when the
 * text on either side of it carries one: the range is then the whole run
 * of text with that same link, so a link can be changed or removed
 * without selecting all of it first.  null when there is no link. */
export function linkRange(
  state: EditorState,
  type: MarkType,
): { from: number; to: number; href: string } | null {
  const { from, to, empty, $from } = state.selection
  if (!empty) {
    let href: string | null = null
    state.doc.nodesBetween(from, to, (node) => {
      const mark = type.isInSet(node.marks)
      if (mark && href === null) href = String(mark.attrs.href ?? '')
    })
    return href === null ? null : { from, to, href }
  }
  const parent = $from.parent
  const start = $from.start()
  const offset = $from.parentOffset
  // The children of the block, with where each begins.
  const kids: Array<{ node: ProseMirrorNode; at: number }> = []
  parent.forEach((node, at) => kids.push({ node, at }))
  // The child at the caret: the one after it, or else the one before.
  let i = kids.findIndex((k) => k.at <= offset && offset < k.at + k.node.nodeSize && type.isInSet(k.node.marks))
  if (i < 0) i = kids.findIndex((k) => k.at + k.node.nodeSize === offset && type.isInSet(k.node.marks))
  if (i < 0) return null
  const mark = type.isInSet(kids[i].node.marks)!
  let first = i
  let last = i
  while (first > 0 && mark.isInSet(kids[first - 1].node.marks)) first--
  while (last < kids.length - 1 && mark.isInSet(kids[last + 1].node.marks)) last++
  return {
    from: start + kids[first].at,
    to: start + kids[last].at + kids[last].node.nodeSize,
    href: String(mark.attrs.href ?? ''),
  }
}

/** The change that links the selection to href; see setLink.  null
 * when there is nothing to do: no address, and no link to remove. */
export function linkTransaction(
  state: EditorState,
  type: MarkType,
  href: string,
): Transaction | null {
  const range = linkRange(state, type)
  const { from, to, empty } = state.selection
  const tr = state.tr
  if (range) {
    // Change or remove the link the selection is in.
    tr.removeMark(range.from, range.to, type)
    if (href) tr.addMark(range.from, range.to, type.create({ href }))
  } else if (!href) {
    return null
  } else if (empty) {
    // Nothing to put the link on: the address is its own text.
    tr.insert(from, state.schema.text(href, [type.create({ href })]))
  } else {
    tr.addMark(from, to, type.create({ href }))
  }
  return tr
}

/** The image the selection is on, and where, or null. */
export function selectedImage(state: EditorState): { pos: number; node: ProseMirrorNode } | null {
  const sel = state.selection
  if (sel instanceof NodeSelection && sel.node.type.name === 'image') return { pos: sel.from, node: sel.node }
  return null
}

/** The transaction that sets the selected image's alt text, or null when
 * no image is selected.  Line breaks become spaces: alt text is one line
 * in the Markdown. */
export function imageAltTransaction(state: EditorState, alt: string): Transaction | null {
  const img = selectedImage(state)
  if (!img) return null
  const text = alt.replace(/[\r\n]+/g, ' ').trim()
  const tr = state.tr.setNodeMarkup(img.pos, undefined, { ...img.node.attrs, alt: text })
  // setNodeMarkup maps the selection off the node: keep it on the image.
  return tr.setSelection(NodeSelection.create(tr.doc, img.pos))
}

/** The transaction that puts node in a paragraph of its own at the
 * selection: in the empty paragraph the caret is in, or in a new one
 * after the block the caret is in. */
export function ownParagraphTransaction(state: EditorState, node: ProseMirrorNode): Transaction {
  const para = state.schema.nodes.paragraph
  const { $from } = state.selection
  const block = $from.parent
  if (block.type === para && block.content.size === 0) {
    return state.tr.replaceWith($from.before(), $from.after(), para.create(null, node))
  }
  const at = $from.depth > 0 ? $from.after(Math.min($from.depth, 1)) : state.doc.content.size
  const tr = state.tr.insert(at, para.create(null, node))
  return tr.setSelection(NodeSelection.create(tr.doc, at + 1))
}

export async function createEditor(
  root: HTMLElement,
  onChange?: (markdown: string) => void,
): Promise<EditorHandle> {
  let changeCb = onChange
  let selectionCb: ((commands: Set<ToolbarCommand>) => void) | undefined
  let imageClickCb: ((alt: string, src: string) => void) | undefined

  // A click on an image selects it and asks for its alt text.
  const imageClickPlugin = $prose(
    () =>
      new Plugin({
        props: {
          handleClickOn(view, _pos, node, nodePos, _event, direct) {
            if (!direct || node.type.name !== 'image' || !imageClickCb) return false
            view.dispatch(view.state.tr.setSelection(NodeSelection.create(view.state.doc, nodePos)))
            const cb = imageClickCb
            const alt = String(node.attrs.alt ?? '')
            const src = String(node.attrs.src ?? '')
            // After the click is done with, so the box takes the focus.
            setTimeout(() => cb(alt, src), 0)
            return true
          },
        },
      }),
  )

  const editor = await Editor.make()
    .config((ctx) => {
      ctx.set(rootCtx, root)
      ctx.get(listenerCtx).markdownUpdated((ctx, markdown) => {
        // The listener reports a change after a pause, from the last
        // transaction it saw.  If a document was loaded in the meantime,
        // that transaction belongs to the page that was replaced, and
        // what it reports is no longer in the editor: drop it.
        if (markdown !== getMarkdown()(ctx)) return
        changeCb?.(markdown)
      })
      // The caret can move without the document changing, and vice versa;
      // both change which toolbar commands apply.
      ctx.get(listenerCtx).selectionUpdated((ctx) => {
        selectionCb?.(activeCommands(ctx))
      })
    })
    .use(commonmark)
    .use(gfm)
    .use(listener)
    .use(history)
    // Without it, a click in the gap between two blocks does nothing:
    // there is no text there to put the caret in.
    .use(gapCursorPlugin)
    // It marks the empty page, so the placeholder can be drawn in it.
    .use(placeholderPlugin)
    .use(assetImagePlugin)
    .use(imageClickPlugin)
    .create()

  const call = <T>(cmd: $Command<T>, payload?: T) => {
    editor.action(callCommand(cmd.key, payload))
  }

  const handle: EditorHandle = {
    setMarkdown(md: string) {
      editor.action(replaceAll(md))
    },
    load(md: string) {
      // A flushed replace builds a fresh editor state: the listener
      // starts from the new document, so the load is not a change, and
      // the undo history starts empty, so undo cannot step back into
      // the page that was open before.
      editor.action(replaceAll(md, true))
      return editor.action(getMarkdown())
    },
    getMarkdown() {
      return editor.action(getMarkdown())
    },
    run(cmd: ToolbarCommand) {
      switch (cmd) {
        case 'bold':
          call(toggleStrongCommand)
          break
        case 'italic':
          call(toggleEmphasisCommand)
          break
        case 'strike':
          call(toggleStrikethroughCommand)
          break
        case 'code':
          call(toggleInlineCodeCommand)
          break
        case 'h1':
          call(wrapInHeadingCommand, 1)
          break
        case 'h2':
          call(wrapInHeadingCommand, 2)
          break
        case 'h3':
          call(wrapInHeadingCommand, 3)
          break
        case 'h4':
          call(wrapInHeadingCommand, 4)
          break
        case 'paragraph':
          call(turnIntoTextCommand)
          break
        case 'bulletList':
          call(wrapInBulletListCommand)
          break
        case 'orderedList':
          call(wrapInOrderedListCommand)
          break
        case 'blockquote':
          call(wrapInBlockquoteCommand)
          break
        case 'codeBlock':
          call(createCodeBlockCommand)
          break
        case 'hr':
          call(insertHrCommand)
          break
        case 'link':
          call(toggleLinkCommand, { href: '' })
          break
        case 'unlink':
          call(toggleLinkCommand, { href: '' })
          break
        case 'image':
          call(insertImageCommand, { src: '', alt: '' })
          break
      }
    },
    setLink(href: string) {
      const view = editor.ctx.get(editorViewCtx)
      const tr = linkTransaction(view.state, linkSchema.type(editor.ctx), href)
      if (tr) view.dispatch(tr)
      view.focus()
    },
    getLink() {
      const view = editor.ctx.get(editorViewCtx)
      return linkRange(view.state, linkSchema.type(editor.ctx))?.href ?? ''
    },
    insertImage(src: string, alt?: string) {
      call(insertImageCommand, { src, alt: alt ?? '' })
    },
    insertVideo(src: string, title: string) {
      const view = editor.ctx.get(editorViewCtx)
      const image = view.state.schema.nodes.image.create({ src, alt: title, title: '' })
      view.dispatch(ownParagraphTransaction(view.state, image))
      view.focus()
    },
    onImageClick(fn: (alt: string, src: string) => void) {
      imageClickCb = fn
    },
    setImageAlt(alt: string) {
      const view = editor.ctx.get(editorViewCtx)
      const tr = imageAltTransaction(view.state, alt)
      if (!tr) return false
      view.dispatch(tr)
      view.focus()
      return true
    },
    async destroy() {
      await editor.destroy()
    },
    onChange(fn: (markdown: string) => void) {
      changeCb = fn
    },
    getActiveCommands() {
      return activeCommands(editor.ctx)
    },
    onSelectionChange(fn: (commands: Set<ToolbarCommand>) => void) {
      selectionCb = fn
      fn(activeCommands(editor.ctx))
    },
    focusStart() {
      const view = editor.ctx.get(editorViewCtx)
      // Put the caret at the start of the first line, then take the
      // focus, so the next keystroke lands there.
      view.dispatch(
        view.state.tr.setSelection(selectionAtStart(view.state.doc)),
      )
      view.focus()
    },
  }

  return handle
}
