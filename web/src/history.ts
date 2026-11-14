// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The history picker.
//
// The history of a page is the commits that touched it.  Picking one
// shows what that version said, and can put it back into the working
// copy — an edit, like any other, which is then published.

import type { Version } from './api'

export interface HistoryOptions {
  title: string
  versions: Version[]
  /** What a version said, shown when it is picked. */
  preview: (hash: string) => Promise<{ title: string; body: string }>
  /** Put a version back into the working copy. */
  restore: (hash: string) => Promise<void>
}

function formatDate(iso: string): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString()
}

export function showHistory(opts: HistoryOptions): Promise<void> {
  return new Promise((resolve) => {
    const dlg = document.createElement('dialog')
    dlg.className = 'modal history'

    const heading = document.createElement('h2')
    heading.textContent = `History of ${opts.title}`
    dlg.append(heading)

    const list = document.createElement('ul')
    list.className = 'history-list'
    dlg.append(list)

    const preview = document.createElement('div')
    preview.className = 'history-preview'
    dlg.append(preview)

    const row = document.createElement('div')
    row.className = 'modal-actions'
    dlg.append(row)

    const restoreBtn = document.createElement('button')
    restoreBtn.type = 'button'
    restoreBtn.className = 'primary'
    restoreBtn.textContent = 'Restore this version'
    restoreBtn.disabled = true
    row.append(restoreBtn)

    const closeBtn = document.createElement('button')
    closeBtn.type = 'button'
    closeBtn.textContent = 'Close'
    row.append(closeBtn)

    let selected: Version | null = null

    for (const v of opts.versions) {
      const item = document.createElement('li')
      const button = document.createElement('button')
      button.type = 'button'
      button.className = 'history-item'
      button.textContent = v.message

      const meta = document.createElement('span')
      meta.className = 'history-meta'
      meta.textContent = `${v.short} · ${v.author} · ${formatDate(v.date)}`

      item.append(button, meta)
      list.append(item)

      button.addEventListener('click', async () => {
        for (const other of list.querySelectorAll('.history-item')) {
          other.classList.remove('selected')
        }
        button.classList.add('selected')
        selected = v
        restoreBtn.disabled = false
        preview.textContent = 'Loading…'
        try {
          const content = await opts.preview(v.hash)
          const title = document.createElement('h3')
          title.textContent = content.title
          const body = document.createElement('pre')
          body.textContent = content.body
          preview.replaceChildren(title, body)
        } catch (err) {
          preview.textContent = `That version could not be read: ${String(err)}`
        }
      })
    }

    restoreBtn.addEventListener('click', async () => {
      if (!selected) return
      restoreBtn.disabled = true
      restoreBtn.textContent = 'Restoring…'
      try {
        await opts.restore(selected.hash)
        dlg.close('restored')
      } catch (err) {
        restoreBtn.disabled = false
        restoreBtn.textContent = 'Restore this version'
        preview.textContent = `That version could not be restored: ${String(err)}`
      }
    })

    closeBtn.addEventListener('click', () => dlg.close())

    dlg.addEventListener('close', () => {
      dlg.remove()
      resolve()
    })

    document.body.append(dlg)
    dlg.showModal()
  })
}
