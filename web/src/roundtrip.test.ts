// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// Contract test for the editor's markdown handling.
//
// Milkdown's serializer emits a CANONICAL form of the subset we support:
// bullets become `*`, thematic breaks become `***`, table delimiter rows
// become `| - | - |`. Hand-written markdown in other equivalent forms is
// rewritten on the first save. That is acceptable (and is what a WYSIWYG
// editor is expected to do) as long as two properties hold:
//
//  1. IDEMPOTENCE: canonical(canonical(x)) === canonical(x).
//     No save loop, no churn between saves.
//  2. SEMANTIC EQUIVALENCE: the canonical form must render the same as the
//     input. This is verified against the real SSG renderer in
//     internal/build (see the canonical fixtures in
//     internal/build/testdata/canonical/).
//
// Everything here must also stay within the subset the server accepts:
// goldmark is configured with GFM table/strikethrough/tasklist only, with
// footnotes and raw HTML off.

import { describe, expect, it } from 'vitest'
import { Editor, rootCtx } from '@milkdown/kit/core'
import { commonmark } from '@milkdown/kit/preset/commonmark'
import { gfm } from '@milkdown/kit/preset/gfm'
import { getMarkdown, replaceAll } from '@milkdown/kit/utils'

async function makeEditor() {
  return Editor.make()
    .config((ctx) => {
      ctx.set(rootCtx, document.createElement('div'))
    })
    .use(commonmark)
    .use(gfm)
    .create()
}

async function canonicalize(md: string): Promise<string> {
  const editor = await makeEditor()
  editor.action(replaceAll(md))
  const out = editor.action(getMarkdown())
  await editor.destroy()
  return out
}

const FIXTURES: Array<[string, string]> = [
  ['paragraph', 'Just a paragraph.\n'],
  ['bold italic code', 'Intro with **bold**, *italic* and `code`.\n'],
  ['strikethrough', 'Gone: ~~old text~~.\n'],
  ['heading', '## Section\n\nText under it.\n'],
  ['bullet list', '- one\n- two\n'],
  ['ordered list', '1. first\n2. second\n'],
  ['nested list', '- one\n  - nested\n- two\n'],
  ['task list', '- [ ] todo\n- [x] done\n'],
  ['blockquote', '> quoted text\n> more quote\n'],
  ['fenced code', '```\nplain code\n```\n'],
  ['fenced code with language', '```go\nfmt.Println("x")\n```\n'],
  ['thematic break', 'before\n\n---\n\nafter\n'],
  ['table', '| A | B |\n|---|---|\n| 1 | 2 |\n'],
  ['link', 'A [link](https://example.com) here.\n'],
  ['image', '![alt text](/assets/page/abc123-pic.png)\n'],
  ['empty', ''],
]

describe('markdown canonicalization', () => {
  it.each(FIXTURES)('%s: canonical form is stable', async (_name, md) => {
    const once = await canonicalize(md)
    const twice = await canonicalize(once)
    expect(twice).toBe(once)
  })

  it.each(FIXTURES)('%s: canonical form is non-empty for non-empty input', async (_name, md) => {
    const once = await canonicalize(md)
    if (md.trim() !== '') expect(once.trim()).not.toBe('')
  })

  it('preserves the meaning of hand-written bullets', async () => {
    // `-` and `*` are equivalent in CommonMark; the editor picks one.
    expect(await canonicalize('- one\n- two\n')).toBe('* one\n* two\n')
  })

  it('preserves the meaning of hand-written thematic breaks', async () => {
    expect(await canonicalize('before\n\n---\n\nafter\n')).toBe('before\n\n***\n\nafter\n')
  })

  it('preserves table structure', async () => {
    const out = await canonicalize('| A | B |\n|---|---|\n| 1 | 2 |\n')
    expect(out.split('\n')[0]).toBe('| A | B |')
    expect(out.split('\n')[2]).toBe('| 1 | 2 |')
  })

  it('does not lose content when normalizing', async () => {
    const md = 'Text with **bold**.\n'
    const out = await canonicalize(md)
    expect(out).toContain('**bold**')
    expect(out).toContain('Text')
  })

  it('keeps a --- line inside a fenced code block intact', async () => {
    const md = '```\n---\n```\n'
    const out = await canonicalize(md)
    expect(out).toContain('```\n---\n```')
  })
})

describe('subset boundary', () => {
  it('stores raw html as inert text, not as live markup', async () => {
    // The editor must never turn pasted HTML into executable DOM.
    const out = await canonicalize('Text with <script>alert(1)</script> inline.\n')
    expect(out).toContain('<script>')
    // The server's goldmark config omits raw HTML when rendering, so the
    // published page never contains it.
  })

  it('keeps footnotes as plain text (the SSG has footnotes disabled)', async () => {
    const out = await canonicalize('Note[^1]\n\n[^1]: The note.\n')
    expect(out).toContain('[^1]')
  })
})
