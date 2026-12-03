// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// Entry point: import the editor styles, then boot the app.
import '@milkdown/kit/prose/view/style/prosemirror.css'
import '@milkdown/kit/prose/tables/style/tables.css'
import '@milkdown/kit/prose/gapcursor/style/gapcursor.css'
import './style.css'
import './app'
import { withBase } from './base'

// The apps bar (scribe-serve(8), APPS), the same script every app
// loads; it draws nothing when there are no apps.
const bar = document.createElement('script')
bar.src = withBase('/apps/bar.js')
bar.defer = true
document.head.appendChild(bar)
