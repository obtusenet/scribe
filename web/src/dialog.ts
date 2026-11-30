// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// Non-blocking modal dialogs. Native <dialog> gives focus trapping, ESC
// handling and inertness for free; the old confirm()/prompt() calls blocked
// the whole UI (including the editor) while they were open.

export interface DialogButton {
  label: string
  value: string
  kind?: 'primary' | 'danger'
}

function buildDialog(title: string, bodyText?: string): HTMLDialogElement {
  const dlg = document.createElement('dialog')
  dlg.className = 'modal'
  const h = document.createElement('h2')
  h.textContent = title
  dlg.append(h)
  if (bodyText) {
    const p = document.createElement('p')
    p.className = 'modal-body'
    p.textContent = bodyText
    dlg.append(p)
  }
  return dlg
}

function addButtonRow(dlg: HTMLDialogElement): HTMLDivElement {
  const row = document.createElement('div')
  row.className = 'modal-actions'
  dlg.append(row)
  return row
}

/** Show a dialog with buttons; resolves with the chosen button's value
 * (or '' if dismissed with ESC). */
export function showDialog(opts: {
  title: string
  body?: string
  buttons: DialogButton[]
}): Promise<string> {
  return new Promise((resolve) => {
    const dlg = buildDialog(opts.title, opts.body)
    const row = addButtonRow(dlg)
    for (const b of opts.buttons) {
      const btn = document.createElement('button')
      btn.type = 'button'
      btn.textContent = b.label
      if (b.kind) btn.classList.add(b.kind)
      btn.addEventListener('click', () => dlg.close(b.value))
      row.append(btn)
    }
    dlg.addEventListener('close', () => {
      const value = dlg.returnValue
      dlg.remove()
      resolve(value)
    })
    document.body.append(dlg)
    dlg.showModal()
  })
}

/** Ask for a single value. Resolves with null when cancelled.  An empty
 * value is a cancel too, unless allowEmpty: then it is the answer.  Enter
 * in the field is OK. */
export function showPrompt(opts: {
  title: string
  label: string
  value?: string
  placeholder?: string
  /** A line under the title saying what the value is for. */
  body?: string
  allowEmpty?: boolean
}): Promise<string | null> {
  return new Promise((resolve) => {
    const dlg = buildDialog(opts.title, opts.body)
    const label = document.createElement('label')
    label.className = 'modal-field'
    const span = document.createElement('span')
    span.textContent = opts.label
    const input = document.createElement('input')
    input.type = 'text'
    input.value = opts.value ?? ''
    input.placeholder = opts.placeholder ?? ''
    label.append(span, input)
    dlg.append(label)

    const row = addButtonRow(dlg)
    const cancel = document.createElement('button')
    cancel.type = 'button'
    cancel.textContent = 'Cancel'
    cancel.addEventListener('click', () => dlg.close(''))
    const ok = document.createElement('button')
    ok.type = 'button'
    ok.textContent = 'OK'
    ok.classList.add('primary')
    ok.addEventListener('click', () => dlg.close('ok'))
    row.append(cancel, ok)
    input.addEventListener('keydown', (e) => {
      if (e.key === 'Enter' && !e.isComposing) {
        e.preventDefault()
        dlg.close('ok')
      }
    })

    dlg.addEventListener('close', () => {
      const value = dlg.returnValue === 'ok' ? input.value : null
      dlg.remove()
      resolve(value === null || (value === '' && !opts.allowEmpty) ? null : value)
    })
    document.body.append(dlg)
    dlg.showModal()
    input.focus()
    input.select()
  })
}

export interface FormField {
  name: string
  label: string
  value?: string
  placeholder?: string
  /** Filled from another field until the user edits it by hand. */
  deriveFrom?: string
}

/** Ask for several values at once. Resolves with null when cancelled.
 *
 * A field with `deriveFrom` is kept in sync with the named field until the
 * user types in it, after which their value wins. */
export function showForm(opts: {
  title: string
  fields: FormField[]
  submitLabel?: string
  /** A line under the title saying what the form is for. */
  body?: string
  /** Why the values cannot be taken, shown in the form, or '' to take
   * them. */
  validate?: (values: Record<string, string>) => string
}): Promise<Record<string, string> | null> {
  return new Promise((resolve) => {
    const dlg = buildDialog(opts.title, opts.body)
    const inputs = new Map<string, HTMLInputElement>()
    const touched = new Set<string>()

    for (const field of opts.fields) {
      const label = document.createElement('label')
      label.className = 'modal-field'
      const span = document.createElement('span')
      span.textContent = field.label
      const input = document.createElement('input')
      input.type = 'text'
      input.value = field.value ?? ''
      input.placeholder = field.placeholder ?? ''
      input.addEventListener('input', () => touched.add(field.name))
      label.append(span, input)
      dlg.append(label)
      inputs.set(field.name, input)
    }

    // Keep derived fields in sync until the user overrides them.
    for (const field of opts.fields) {
      if (!field.deriveFrom) continue
      const source = inputs.get(field.deriveFrom)
      const target = inputs.get(field.name)
      if (!source || !target) continue
      source.addEventListener('input', () => {
        if (touched.has(field.name)) return
        target.value = source.value
      })
    }

    const problem = document.createElement('p')
    problem.className = 'modal-problem'
    problem.setAttribute('role', 'alert')
    problem.hidden = true
    dlg.append(problem)

    const row = addButtonRow(dlg)
    const cancel = document.createElement('button')
    cancel.type = 'button'
    cancel.textContent = 'Cancel'
    cancel.addEventListener('click', () => dlg.close(''))
    const ok = document.createElement('button')
    ok.type = 'button'
    ok.textContent = opts.submitLabel ?? 'OK'
    ok.classList.add('primary')
    const submit = () => {
      const values: Record<string, string> = {}
      for (const [name, input] of inputs) values[name] = input.value
      const why = opts.validate?.(values) ?? ''
      if (why) {
        problem.textContent = why
        problem.hidden = false
        return
      }
      dlg.close('submit:' + JSON.stringify(values))
    }
    ok.addEventListener('click', submit)
    for (const input of inputs.values()) {
      // What was wrong is cleared by a change.
      input.addEventListener('input', () => {
        problem.hidden = true
      })
      input.addEventListener('keydown', (e) => {
        if (e.key === 'Enter' && !e.isComposing) {
          e.preventDefault()
          submit()
        }
      })
    }
    row.append(cancel, ok)

    dlg.addEventListener('close', () => {
      const value = dlg.returnValue
      dlg.remove()
      if (!value.startsWith('submit:')) {
        resolve(null)
        return
      }
      resolve(JSON.parse(value.slice('submit:'.length)) as Record<string, string>)
    })
    document.body.append(dlg)
    dlg.showModal()
    const first = inputs.get(opts.fields[0]?.name ?? '')
    if (first) {
      first.focus()
      first.select()
    }
  })
}
