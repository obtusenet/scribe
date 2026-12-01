// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT
//
// The members' administration panel (scribe-members(8)).  It asks
// api/members, relative to this page, and posts one change at a time to
// api/<change>.  Everything shown is set as text.
'use strict'

const $ = (id) => document.getElementById(id)
let data = null

function el(tag, attrs, kids) {
  const e = document.createElement(tag)
  for (const [k, v] of Object.entries(attrs || {})) {
    if (k === 'text') e.textContent = v
    else if (k === 'class') e.className = v
    else e.setAttribute(k, v)
  }
  for (const c of kids || []) e.append(c)
  return e
}

function say(text, bad) {
  $('status').textContent = text
  $('status').classList.toggle('error', !!bad)
}

function day(iso) {
  if (!iso) return ''
  const d = new Date(iso)
  return isNaN(d) ? '' : d.toLocaleDateString()
}

function levelLabel(name) {
  const l = data.levels.find((x) => x.name === name)
  return l ? l.label || l.name : name
}

async function call(what, body) {
  const res = await fetch('api/' + what, {
    method: body ? 'POST' : 'GET',
    credentials: 'same-origin',
    headers: body ? { 'Content-Type': 'application/json', Accept: 'application/json' } : { Accept: 'application/json' },
    body: body ? JSON.stringify(body) : undefined,
  })
  const out = await res.json().catch(() => ({}))
  if (res.status === 401) {
    location.reload() // to the editors' sign-in
    throw new Error('not signed in')
  }
  if (!res.ok) throw new Error(out.error || 'The service answered ' + res.status + '.')
  return out
}

// change posts one change and, done, loads the list again.
async function change(what, body, done) {
  try {
    await call(what, body)
    say(done)
    await load()
  } catch (e) {
    say(e.message, true)
  }
}

function levelSelect(current, id) {
  const sel = el('select', id ? { id } : {})
  for (const l of data.levels) {
    const o = el('option', { value: l.name, text: (l.label || l.name) + (l.paid ? ' (paid)' : '') })
    if (l.name === current) o.selected = true
    sel.append(o)
  }
  if (current && !data.levels.some((l) => l.name === current)) {
    const o = el('option', { value: current, text: current + ' (not a level any more)' })
    o.selected = true
    sel.append(o)
  }
  return sel
}

const STATES = { active: 'Member', deleting: 'Asked to be deleted', deleted: 'Deleted' }
const LICENSES = { accepted: 'Accepted', declined: 'Declined', old: 'An earlier one', '': 'Not yet' }

function row(m) {
  const level = levelSelect(m.level)
  level.setAttribute('aria-label', 'Level of ' + m.email)
  level.addEventListener('change', () => {
    if (!confirm(`Make ${m.email} a member of ${levelLabel(level.value)}?`)) {
      level.value = m.level
      return
    }
    change('level', { email: m.email, level: level.value }, `${m.email} is now at ${levelLabel(level.value)}.`)
  })
  const remove = el('button', { type: 'button', class: 'danger', text: 'Remove…' })
  remove.addEventListener('click', () => {
    if (!confirm(`Remove ${m.email}'s record? Their signet account stays; they can sign up again.`)) return
    change('remove', { email: m.email, confirm: true }, `${m.email} is removed.`)
  })
  return el('tr', { 'data-email': m.email }, [
    el('td', { text: m.name }),
    el('td', { class: 'address', text: m.email }),
    el('td', {}, m.state === 'active' ? [level] : [levelLabel(m.level)]),
    el('td', { text: STATES[m.state] || m.state }),
    el('td', { text: day(m.since) }),
    el('td', { text: day(m.last_seen) }),
    el('td', { text: m.mail ? 'On' : 'Off' }),
    el('td', { class: 'license', text: LICENSES[m.license] ?? m.license }),
    el('td', {}, [remove]),
  ])
}

function render() {
  $('title').textContent = 'Members of ' + data.site
  document.title = 'Members · ' + data.site
  $('who').textContent = 'Signed in as ' + data.admin
  for (const c of document.querySelectorAll('#license-col, td.license')) c.hidden = !data.license

  const waiting = data.members.filter((m) => m.state === 'deleting')
  $('waiting').hidden = waiting.length === 0
  $('waiting-list').replaceChildren(
    ...waiting.map((m) => {
      const locked = el('button', { type: 'button', text: 'Locked in signet' })
      locked.addEventListener('click', () => change('locked', { email: m.email }, `${m.email} is marked deleted.`))
      const restore = el('button', { type: 'button', text: 'Restore' })
      restore.addEventListener('click', () => {
        if (confirm(`Make ${m.email} a member again?`)) change('restore', { email: m.email }, `${m.email} is a member again.`)
      })
      return el('li', {}, [el('strong', { text: m.email }), ` (${m.name}), asked on ${day(m.delete_asked)}`, locked, restore])
    })
  )

  const q = $('filter').value.trim().toLowerCase()
  const shown = data.members.filter((m) => !q || m.email.includes(q) || m.name.toLowerCase().includes(q))
  $('members').tBodies[0].replaceChildren(...shown.map(row))
  for (const c of document.querySelectorAll('td.license')) c.hidden = !data.license
  $('count').textContent = `${shown.length} of ${data.members.length} member${data.members.length === 1 ? '' : 's'}`

  const add = $('add-level')
  add.replaceChildren(...levelSelect('').children)
}

async function load() {
  data = await call('members')
  render()
}

$('filter').addEventListener('input', () => data && render())
$('add').addEventListener('submit', (ev) => {
  ev.preventDefault()
  const email = $('add-email').value.trim()
  change('add', { email, name: $('add-name').value, level: $('add-level').value }, `${email} is a member.`).then(() => {
    if (!$('status').classList.contains('error')) $('add').reset()
  })
})
load().catch((e) => say(e.message, true))
