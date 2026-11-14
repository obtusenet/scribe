// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The placeholder: the hint that shows where the text of an empty page
// goes.
//
// Milkdown does not mark an empty paragraph, so the class the CSS draws
// the placeholder with has to be put there by a plugin.  The rule is a
// plain function, away from the editor, so it can be pinned by tests.

import { $prose } from '@milkdown/kit/utils'
import { Plugin } from '@milkdown/kit/prose/state'
import { Decoration, DecorationSet } from '@milkdown/kit/prose/view'
import type { Node } from '@milkdown/kit/prose/model'

/** The class the placeholder is drawn on. */
export const EMPTY_CLASS = 'is-empty'

/** True when the page has nothing on it: one block, and it is empty.
 *
 * A page that has any text in it is not empty, whatever its first
 * paragraph looks like — the placeholder is for a page that has not
 * been written yet, not for a paragraph in the middle of a page. */
export function isEmptyDoc(doc: Node): boolean {
  if (doc.childCount !== 1) return false
  const first = doc.firstChild
  return !!first && first.isTextblock && first.content.size === 0
}

/** Mark the empty page, so the placeholder can be drawn in it. */
export const placeholderPlugin = $prose(
  () =>
    new Plugin({
      props: {
        decorations(state) {
          const doc = state.doc
          if (!isEmptyDoc(doc)) return null
          const first = doc.firstChild
          if (!first) return null
          return DecorationSet.create(doc, [
            Decoration.node(0, first.nodeSize, { class: EMPTY_CLASS }),
          ])
        },
      },
    }),
)
