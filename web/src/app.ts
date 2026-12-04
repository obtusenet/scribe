// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// App shell: sidebar of pages, front-matter form, Milkdown editor, and the
// save/publish/conflict flows.

import { api, ApiError, ConflictError } from './api'
import { showDialog, showForm, showPrompt } from './dialog'
import { showHistory } from './history'
import { slugify, splitTagsField, validSlug } from './slug'
import { setupDetails, setupSidebarResize, setupZoom, showDetails } from './layout'
import type { Frontmatter, PageDoc, PageSummary, SearchHit } from './api'
import { afterPublish, dateFor, formFields } from './doc-state'
import { parseVideo, videoProblem } from './video'
import { busyLabel, publishBusy, publishDone, publishFailed, setupNotice, showNotice } from './notice'
import { createEditor, type EditorHandle, type ToolbarCommand } from './editor'
import { accountPath } from './base'
import { controlsFor, EVERYTHING, mayFrom, type May } from './roles'
import { outcome, refusal } from './outcome'
import { typeOptions, type ThemeInfo } from './pagetype'
import { accessField, accessOptions, type Level, type SiteInfo } from './access'
import {
  askChoices,
  askInfo,
  blockFields,
  blockValue,
  choiceOptions,
  choicesAsLevels,
  ownField,
  withBlockValue,
  type AddonField,
  type AddonsInfo,
  type Blocks,
  type Choice,
  type Info,
} from './addons'
import { imageMarkdown, insertAt, loadView, saveView } from './source'
import {
  facets,
  isFiltering,
  loadFilter,
  matches,
  MINE,
  NONE,
  sanitize,
  saveFilter,
  STATE_CHOICES,
  visible,
  type Facets,
  type Filter,
  type StateFilter,
} from './filter'

const el = <T extends HTMLElement>(id: string): T => {
  const node = document.getElementById(id)
  if (!node) throw new Error(`missing element #${id}`)
  return node as T
}

interface State {
  doc: PageDoc | null
  dirty: boolean
  saving: boolean
  /** The editor's canonical markdown for the loaded document. A change
   * event carrying this text is not an edit. */
  baseline: string
  /** The last page list, so the sidebar can be re-rendered without a
   * round trip when the dirty state changes. */
  pages: PageSummary[]
  /** True once the user has typed in the slug field. Until then the slug
   * follows the title. */
  slugTouched: boolean
  /** The name of the person signed in. It fills in the author of a page
   * that names nobody. */
  user: string
  /** True once the author field has been typed in by hand. The name of
   * the person signed in does not overwrite it. */
  authorEdited: boolean
  /** True while an autosave is in flight. */
  autosaving: boolean
  /** What the signed-in user's role allows, from /api/me. */
  may: May
  /** The filters the user chose.  What is shown is this with whatever no
   * page has any more taken off (sanitize). */
  filter: Filter
  /** What the search found, while the search field is in use. */
  hits: SearchHit[] | null
  /** The site's theme, for the Page type menu; null until it loads, or
   * when it does not. */
  theme: ThemeInfo | null
  /** Why the theme did not load, shown under the menu. */
  themeError: string
  /** What the editor needs of site.yaml (the video providers); null
   * until it loads, or when it does not. */
  site: SiteInfo | null
  /** Why site.yaml did not load. */
  siteError: string
  /** True while the page is shown as Markdown, in the text box, rather
   * than in the formatted editor. */
  markdownView: boolean
  /** What the site's add-ons add to the page details; null until it
   * loads, or when it does not. */
  addons: AddonsInfo | null
  /** Why the add-ons did not load. */
  addonsError: string
  /** The choices of Access and of the add-ons' checks and choice fields, by field
   * key, as their add-ons gave them. */
  choices: Record<string, Choice[]>
  /** Why an add-on gave no choices for a field, by field key. */
  choiceErrors: Record<string, string>
  /** What the add-ons say of the fields, by field key. */
  addonInfo: Record<string, Info>
}

/** How long the editor waits after the last keystroke before it saves. */
const AUTOSAVE_DELAY_MS = 2000

const state: State = {
  doc: null,
  dirty: false,
  saving: false,
  baseline: '',
  pages: [],
  slugTouched: false,
  user: '',
  authorEdited: false,
  autosaving: false,
  may: EVERYTHING,
  filter: loadFilter(),
  hits: null,
  theme: null,
  themeError: '',
  site: null,
  siteError: '',
  markdownView: false,
  addons: null,
  addonsError: '',
  choices: {},
  choiceErrors: {},
  addonInfo: {},
}
let editor: EditorHandle | null = null
/** The Markdown view's text box; see source.ts. */
let source: HTMLTextAreaElement | null = null

/** The body as it is on the screen: the text box's, word for word, in
 * the Markdown view, and the formatted editor's canonical Markdown
 * otherwise. */
function currentBody(): string {
  if (state.markdownView && source) return source.value
  return editor?.getMarkdown() ?? state.doc?.body ?? ''
}
/** Toolbar buttons by command, so active state can be toggled. */
const toolbarButtons = new Map<ToolbarCommand, HTMLButtonElement>()

// ---------------------------------------------------------------- the theme

async function loadTheme() {
  try {
    state.theme = await api.theme()
    state.themeError = ''
  } catch (err) {
    state.theme = null
    state.themeError = errorMessage(err)
  }
  try {
    state.site = await api.site()
    state.siteError = ''
  } catch (err) {
    state.site = null
    state.siteError = errorMessage(err)
  }
  await loadAddons()
  if (state.doc) {
    renderPageType(el<HTMLSelectElement>('fm-template').value)
    renderAccess(checkedAccess())
    renderAddonFields(currentBlocks())
    scheduleAddonInfo()
  }
  renderSidebar(state.pages)
}

// ---------------------------------------------------------------- rendering

function setStatus(text: string, kind: 'info' | 'error' | 'ok' = 'info') {
  const s = el<HTMLDivElement>('status')
  s.textContent = text
  s.dataset.kind = kind
}

// The search.
//
// The field in the sidebar asks the server for the pages whose title or
// text hold every word; the answer replaces the page list until the
// field is cleared.

let searchTimer: number | undefined

function renderSearchResults(hits: SearchHit[], f: Filter) {
  const list = el<HTMLUListElement>('page-list')
  list.replaceChildren()
  const bySlug = new Map(state.pages.map((p) => [p.slug, p]))
  const shown = visible(hits, f, state.user, null, (h) => bySlug.get(h.slug))
  showCount(shown.length, hits.length, f)
  if (shown.length === 0 && isFiltering(f) && hits.length > 0) list.append(noMatch())
  for (const { item: hit } of shown) {
    const li = document.createElement('li')
    li.className = 'page-item search-hit'

    const dot = document.createElement('span')
    dot.className = 'dot ' + (hit.state || 'draft')
    dot.title = stateLabel(hit.state || 'draft')

    const link = document.createElement('button')
    link.type = 'button'
    link.className = 'page-link'
    link.textContent = hit.title || hit.slug
    link.addEventListener('click', () => {
      el<HTMLInputElement>('search-input').value = ''
      state.hits = null
      void selectPage(hit.slug)
    })

    li.append(dot, link)
    const hitLock = accessMark(bySlug.get(hit.slug)?.access)
    if (hitLock) li.append(hitLock)

    if (hit.snippet) {
      const snippet = document.createElement('span')
      snippet.className = 'search-snippet'
      snippet.textContent = hit.snippet
      li.append(snippet)
    }
    list.append(li)
  }
}

function showSearchResults(query: string) {
  const term = query.trim()
  if (!term) {
    state.hits = null
    renderSidebar(state.pages)
    return
  }
  api
    .search(term)
    .then((hits) => {
      // The field may have been cleared while the search was out.
      if (!el<HTMLInputElement>('search-input').value.trim()) return
      state.hits = hits
      renderSidebar(state.pages)
    })
    .catch((err) => setStatus(errorMessage(err), 'error'))
}

// The filters.
//
// Three selects under the search field narrow the list, or the search's
// hits, by state, author and tag.  The choices come
// from the pages themselves, with how many pages each has.

/** The filter in force: the chosen one, less what no page has. */
function effectiveFilter(fs: Facets): Filter {
  return sanitize(state.filter, fs, state.user)
}

/** Fill a select with its options, unless they are the ones it has: a
 * select rebuilt while open would close under the user. */
function setOptions(select: HTMLSelectElement, options: Array<[string, string]>, value: string) {
  const key = JSON.stringify(options)
  if (select.dataset.options !== key) {
    select.dataset.options = key
    select.replaceChildren(
      ...options.map(([v, label]) => {
        const o = document.createElement('option')
        o.value = v
        o.textContent = label
        return o
      }),
    )
  }
  select.value = value
  select.classList.toggle('on', value !== '' && value !== 'all')
}

function renderFilterControls(fs: Facets, f: Filter) {
  const stateOptions = STATE_CHOICES.map(([s, label]): [string, string] => {
    if (s === 'all') return [s, label]
    const n = state.pages.filter((p) => matches(p, { state: s, author: '', tag: '', access: '' }, state.user)).length
    return [s, `${label} (${n})`]
  })
  setOptions(el<HTMLSelectElement>('filter-state'), stateOptions, f.state)

  const authors: Array<[string, string]> = [['', 'Anyone']]
  if (state.user.trim()) authors.push([MINE, `Mine (${fs.mine})`])
  for (const a of fs.authors) authors.push([a.value, `${a.value} (${a.count})`])
  if (fs.noAuthor > 0 && fs.authors.length > 0) authors.push([NONE, `No author (${fs.noAuthor})`])
  setOptions(el<HTMLSelectElement>('filter-author'), authors, f.author)

  const tags: Array<[string, string]> = [['', 'Any tag']]
  for (const t of fs.tags) tags.push([t.value, `${t.value} (${t.count})`])
  if (fs.untagged > 0 && fs.tags.length > 0) tags.push([NONE, `Untagged (${fs.untagged})`])
  const tagSelect = el<HTMLSelectElement>('filter-tag')
  setOptions(tagSelect, tags, f.tag)
  // A site with no tags has nothing to filter by.
  tagSelect.hidden = fs.tags.length === 0

  // Who the pages are for: shown once a page names a level.
  const audiences: Array<[string, string]> = [['', 'Any level'], [NONE, `Public (${fs.public})`]]
  for (const l of fs.levels) audiences.push([l.value, `${levelLabel(l.value)} (${l.count})`])
  const accessSelect = el<HTMLSelectElement>('filter-access')
  setOptions(accessSelect, audiences, f.access ?? '')
  accessSelect.hidden = fs.levels.length === 0
}

/** A level's label, as the add-on that serves the restricted pages
 * offers it, or its name. */
function levelLabel(name: string): string {
  return accessLevels()?.find((l) => l.name === name)?.label || name
}

/** A lock on a page for members, naming who it is for; null for a
 * public page. */
function accessMark(access: string[] | undefined): HTMLSpanElement | null {
  if (!access || access.length === 0) return null
  const lock = document.createElement('span')
  lock.className = 'access-mark'
  const who = 'For ' + access.map(levelLabel).join(', ')
  lock.title = who
  lock.setAttribute('aria-label', who)
  lock.innerHTML =
    '<svg viewBox="0 0 24 24" width="12" height="12" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/></svg>'
  return lock
}

/** Say how many of the list the filter shows, and offer to clear it. */
function showCount(shown: number, total: number, f: Filter) {
  el<HTMLDivElement>('filter-summary').hidden = !isFiltering(f)
  el<HTMLSpanElement>('filter-count').textContent = `${shown} of ${total}`
}

function noMatch(): HTMLLIElement {
  const li = document.createElement('li')
  li.className = 'page-empty'
  li.textContent = 'No pages match the filter.'
  return li
}

function chooseFilter(f: Filter) {
  state.filter = f
  saveFilter(f)
  renderSidebar(state.pages)
}

function readFilter(): Filter {
  return {
    state: el<HTMLSelectElement>('filter-state').value as StateFilter,
    author: el<HTMLSelectElement>('filter-author').value,
    tag: el<HTMLSelectElement>('filter-tag').value,
    access: el<HTMLSelectElement>('filter-access').value,
  }
}

/** The pages the filter shows, in their order. */
function shownPages(): PageSummary[] {
  const f = effectiveFilter(facets(state.pages, state.user))
  return visible(state.pages, f, state.user, null).map((s) => s.item)
}

function renderSidebar(pages: PageSummary[]) {
  state.pages = pages
  const fs = facets(pages, state.user)
  const f = effectiveFilter(fs)
  renderFilterControls(fs, f)
  if (state.hits) {
    renderSearchResults(state.hits, f)
    return
  }
  const list = el<HTMLUListElement>('page-list')
  list.replaceChildren()
  const matched = pages.filter((p) => matches(p, f, state.user)).length
  showCount(matched, pages.length, f)
  if (matched === 0 && isFiltering(f) && pages.length > 0) list.append(noMatch())
  for (const { item: p, outside } of visible(pages, f, state.user, state.doc?.slug ?? null)) {
    const li = document.createElement('li')
    li.className = 'page-item'
    li.dataset.slug = p.slug
    if (state.doc?.slug === p.slug) li.classList.add('active')
    // The open page, listed although the filter leaves it out.
    if (outside) {
      li.classList.add('outside')
      li.title = 'open, but outside the filter'
    }

    const dot = document.createElement('span')
    const pageState = p.state ?? (p.published ? 'published' : 'draft')
    dot.className = 'dot ' + pageState
    dot.title = stateLabel(pageState)

    const link = document.createElement('button')
    link.type = 'button'
    link.className = 'page-link'
    link.textContent = p.title || p.slug
    link.addEventListener('click', () => void selectPage(p.slug))

    li.append(dot, link)
    const lock = accessMark(p.access)
    if (lock) li.append(lock)

    // An unsaved-edit marker: a red circle on the page being edited.
    if (state.doc?.slug === p.slug && state.dirty) {
      const unsaved = document.createElement('span')
      unsaved.className = 'dot unsaved'
      unsaved.title = 'unsaved changes'
      unsaved.setAttribute('aria-label', 'unsaved changes')
      li.append(unsaved)
    }
    list.append(li)
  }
}

/** Re-render the sidebar so the unsaved marker follows the dirty state. */
function refreshSidebarMarker() {
  renderSidebar(state.pages)
}

// setPageState records the state of a page in the cached list, so that
// the sidebar shows it without a round trip: editing a published page
// makes it "modified" straight away.
function setPageState(slug: string, pageState: string) {
  const entry = state.pages.find((p) => p.slug === slug)
  if (entry) {
    entry.state = pageState as PageSummary['state']
    // The author and tags just saved: the filters follow them.
    if (state.doc?.slug === slug) {
      const fm = currentFrontmatter()
      entry.author = (fm.author ?? '').trim() || undefined
      entry.tags = fm.tags && fm.tags.length > 0 ? fm.tags : undefined
      entry.title = fm.title
    }
  }
  refreshSidebarMarker()
}

function renderDoc(doc: PageDoc) {
  // A name typed in by hand belongs to the page it was typed on: it must
  // not follow the editor to another page.
  const samePage = state.doc?.slug === doc.slug
  if (!samePage) state.authorEdited = false
  state.doc = doc
  state.dirty = false
  const fm = doc.frontmatter
  const fields = formFields(doc, {
    user: state.user,
    typedAuthor: el<HTMLInputElement>('fm-author').value,
    authorEdited: state.authorEdited,
  })
  el<HTMLInputElement>('fm-title').value = fields.title
  el<HTMLInputElement>('fm-description').value = fields.description
  el<HTMLInputElement>('fm-author').value = fields.author
  el<HTMLInputElement>('fm-date').value = fields.date
  renderPageType(fields.template)
  renderAccess(fm.access ?? [])
  state.addonInfo = {}
  renderAddonFields(fm.addons)
  scheduleAddonInfo()
  el<HTMLInputElement>('fm-slug').value = fields.slug
  el<HTMLInputElement>('fm-tags').value = fields.tags
  renderID(fields.id)
  state.slugTouched = false
  renderPageState(doc.state ?? (fm.published ? 'published' : 'draft'))
  // A load is not an edit: the editor does not report it, and it
  // answers with its canonical form of the text, which may differ
  // cosmetically from the stored body.  A change that brings the text
  // back to that form is not an edit either.
  state.baseline = editor?.load(doc.body) ?? doc.body
  // The Markdown view shows the body exactly as it is stored.
  if (state.markdownView && source) {
    source.value = doc.body
    state.baseline = doc.body
  }
  refreshSidebarMarker()
  el<HTMLDivElement>('page-title').textContent = fm.title || doc.slug
}

function currentFrontmatter(): Frontmatter {
  const doc = state.doc
  if (!doc) throw new Error('no document loaded')
  const date = el<HTMLInputElement>('fm-date').value
  return {
    ...doc.frontmatter,
    title: el<HTMLInputElement>('fm-title').value,
    description: el<HTMLInputElement>('fm-description').value,
    author: el<HTMLInputElement>('fm-author').value,
    template: el<HTMLSelectElement>('fm-template').value,
    date: dateFor(doc.frontmatter.date, date),
    ...splitTagsField(el<HTMLInputElement>('fm-tags').value),
    access: accessField(checkedAccess()),
    addons: currentBlocks(),
  }
}

/** Fill the Page type menu from the theme, with the page's type chosen.
 * A type the theme lacks is offered as it is, marked, so a save does not
 * quietly change it. */
function renderPageType(current: string) {
  const select = el<HTMLSelectElement>('fm-template')
  const options = typeOptions(state.theme, current)
  select.replaceChildren(
    ...options.map((o) => {
      const opt = document.createElement('option')
      opt.value = o.value
      opt.textContent = o.label
      opt.dataset.description = o.description
      if (o.missing) opt.dataset.missing = 'true'
      return opt
    }),
  )
  select.value = current === 'page' && !options.some((o) => o.value === 'page') ? '' : current
  renderTypeHint()
}

/** The description of the chosen type, or why there is no theme. */
function renderTypeHint() {
  const select = el<HTMLSelectElement>('fm-template')
  const hint = el<HTMLElement>('fm-template-hint')
  const opt = select.selectedOptions[0]
  const missing = opt?.dataset.missing === 'true'
  // An error stays in sight; a description waits behind the i button.
  const error = state.themeError || (missing ? opt?.dataset.description || '' : '')
  const description = error ? '' : opt?.dataset.description || ''
  hint.textContent = error
  hint.dataset.kind = error ? 'error' : ''
  el<HTMLElement>('fm-template-info').textContent = description
  el<HTMLButtonElement>('btn-type-info').hidden = !description
  select.classList.toggle('missing', missing)
  renderAttention()
  renderMailHint()
}

/** What an add-on says of the tags, as the details stand: the members'
 * add-on says whether publishing the page mails the members. */
function renderMailHint() {
  // What an add-on says of the tags (the members' add-on: whether the
  // page is mailed).
  const said = ownField(state.addons, 'tags')?.info ? state.addonInfo['tags'] : undefined
  const text = said?.text ?? ''
  el<HTMLElement>('fm-mail-info').textContent = text
  el<HTMLButtonElement>('btn-mail-info').hidden = text === ''
  const hint = el<HTMLElement>('fm-tags-hint')
  hint.textContent = said?.error ?? ''
  hint.dataset.kind = said?.error ? 'error' : ''
}

/** The levels ticked in the Access boxes, in the boxes' order. */
function checkedAccess(): string[] {
  return [...el<HTMLElement>('fm-access').querySelectorAll<HTMLInputElement>('input[type=checkbox]')]
    .filter((b) => b.checked)
    .map((b) => b.value)
}

/** Fill the Access boxes from the site's levels, ticked as the page has
 * them.  A site with no levels shows none, unless the page names some:
 * then they show, marked, so the reason the publish is refused is on
 * the screen. */
function renderAccess(current: string[]) {
  const options = accessOptions(accessLevels(), current)
  const field = el<HTMLFieldSetElement>('fm-access-field')
  field.hidden = options.length === 0 && !accessError() && !ownField(state.addons, 'access')
  el<HTMLElement>('fm-access').replaceChildren(
    ...options.map((o) => {
      const label = document.createElement('label')
      label.className = 'access-level'
      if (o.missing) label.classList.add('missing')
      const box = document.createElement('input')
      box.type = 'checkbox'
      box.value = o.name
      box.checked = o.checked
      box.addEventListener('change', () => {
        markDirty()
        renderAccessHint()
      })
      label.append(box, ' ' + o.label)
      return label
    }),
  )
  renderAccessHint()
}

/** Who can read the page, behind the i button, or, in sight, why the
 * levels did not load or a ticked level is not the site's. */
function renderAccessHint() {
  const names = checkedAccess()
  const hint = el<HTMLElement>('fm-access-hint')
  const missing = accessOptions(accessLevels(), names).some((o) => o.missing && o.checked)
  const field = ownField(state.addons, 'access')
  const said = field?.info ? state.addonInfo['access'] : undefined
  const error =
    accessError() ||
    (missing
      ? field
        ? `This page names a level ${field.addon} does not offer: it will not be readable until it is unticked.`
        : 'No add-on of the site serves pages for members: this page cannot be published until its levels are unticked.'
      : '') ||
    said?.error ||
    ''
  // The add-on that serves the restricted pages says who can read them.
  const info = error ? '' : (said?.text ?? '')
  hint.textContent = error
  hint.dataset.kind = error ? 'error' : ''
  el<HTMLElement>('fm-access-info').textContent = info
  el<HTMLButtonElement>('btn-access-info').hidden = info === ''
  renderAttention()
}

/** The details' header shows a mark when a detail needs attention, for
 * when they are put away: a page type or a level the site lacks. */
function renderAttention() {
  const opt = el<HTMLSelectElement>('fm-template').selectedOptions[0]
  const typeMissing = opt?.dataset.missing === 'true'
  const names = checkedAccess()
  const accessMissing = accessOptions(accessLevels(), names).some((o) => o.missing && o.checked)
  const siteBroken = accessError() !== '' && names.length > 0
  el<HTMLButtonElement>('meta-attention').hidden = !(state.themeError || typeMissing || accessMissing || siteBroken)
}

// ---------------------------------------------------------------- add-ons

/** Load what the site's add-ons add to the page details, and the
 * choices of their fields, from each add-on. */
async function loadAddons() {
  try {
    state.addons = await api.addons()
    state.addonsError = ''
  } catch (err) {
    state.addons = null
    state.addonsError = errorMessage(err)
  }
  state.choices = {}
  state.choiceErrors = {}
  const asks = (state.addons?.fields ?? [])
    .filter((f) => f.choices)
    .map(async (f) => {
      try {
        state.choices[f.key] = await askChoices(f)
      } catch (err) {
        state.choiceErrors[f.key] = errorMessage(err)
      }
    })
  await Promise.all(asks)
}

/** The Access boxes' levels: the choices of the add-on that serves the
 * restricted pages; none on a site without one; null while they have
 * not loaded, or could not be. */
function accessLevels(): Level[] | null {
  if (state.addons === null) return null
  if (!ownField(state.addons, 'access')) return []
  const choices = state.choices['access']
  return choices ? choicesAsLevels(choices) : null
}

/** Why the Access boxes could not be drawn. */
function accessError(): string {
  if (state.addonsError) return state.addonsError
  return ownField(state.addons, 'access') ? (state.choiceErrors['access'] ?? '') : ''
}

/** The fields of the add-ons' blocks, as drawn, by key. */
const blockInputs = new Map<string, { field: AddonField; read: () => unknown; info: HTMLElement; button: HTMLButtonElement; hint: HTMLElement }>()

/** The page's add-on blocks with the fields' values.  Keys the editor
 * shows no field for are kept as the page has them.  With fields, a
 * block emptied is sent as {}, since a save without blocks keeps the
 * page's. */
function currentBlocks(): Blocks | undefined {
  let blocks = state.doc?.frontmatter.addons
  if (blockInputs.size === 0) return blocks
  for (const [key, b] of blockInputs) blocks = withBlockValue(blocks, key, b.read())
  return blocks ?? {}
}

/** Draw the fields of the add-ons' blocks, filled from the page's. */
function renderAddonFields(blocks: Blocks | undefined) {
  const box = el<HTMLElement>('fm-addon-fields')
  blockInputs.clear()
  box.replaceChildren(
    ...blockFields(state.addons).map((f, i) => {
      const id = `fm-addon-${i}`
      const cell = document.createElement('div')
      cell.className = 'meta-addon'
      const row = document.createElement('div')
      row.className = 'meta-type-row'
      const value = blockValue(blocks, f.key)
      let read: () => unknown
      if (f.kind === 'flag') {
        const label = document.createElement('label')
        label.htmlFor = id
        label.textContent = f.label ?? f.key
        cell.append(label)
        const box = document.createElement('input')
        box.type = 'checkbox'
        box.id = id
        box.checked = value === true
        box.addEventListener('change', () => markDirty())
        row.append(box)
        read = () => box.checked
      } else if (f.kind === 'checks') {
        const title = document.createElement('span')
        title.className = 'meta-addon-title'
        title.id = id + '-label'
        title.textContent = f.label ?? f.key
        cell.append(title)
        const group = document.createElement('div')
        group.className = 'meta-addon-checks'
        group.setAttribute('role', 'group')
        group.setAttribute('aria-labelledby', title.id)
        const have = new Set(Array.isArray(value) ? value.map(String) : [])
        const choices = state.choices[f.key] ?? []
        const names = [...choices.map((c) => c.name), ...[...have].filter((n) => !choices.some((c) => c.name === n))]
        for (const name of names) {
          const c = choices.find((x) => x.name === name)
          const label = document.createElement('label')
          const box = document.createElement('input')
          box.type = 'checkbox'
          box.value = name
          box.checked = have.has(name)
          box.addEventListener('change', () => markDirty())
          label.append(box, ' ' + (c?.label || name))
          if (c?.note) label.title = c.note
          group.append(label)
        }
        row.append(group)
        read = () => [...group.querySelectorAll<HTMLInputElement>('input:checked')].map((b) => b.value)
      } else if (f.kind === 'choice') {
        const label = document.createElement('label')
        label.htmlFor = id
        label.textContent = f.label ?? f.key
        cell.append(label)
        const select = document.createElement('select')
        select.id = id
        const { options, selected } = choiceOptions(state.choices[f.key], value)
        for (const o of options) {
          const opt = document.createElement('option')
          opt.value = o.value
          opt.textContent = o.label
          if (o.note) opt.title = o.note
          select.append(opt)
        }
        select.value = selected
        select.addEventListener('change', () => markDirty())
        row.append(select)
        // Untouched, the page's value goes back as it was read (a
        // value by hand that is not text stays what it was).
        read = () => (select.value === selected ? value : select.value)
      } else {
        const label = document.createElement('label')
        label.htmlFor = id
        label.textContent = f.label ?? f.key
        cell.append(label)
        const input = document.createElement('input')
        input.type = 'text'
        input.id = id
        input.value = value === undefined || value === null ? '' : String(value)
        input.addEventListener('input', () => markDirty())
        row.append(input)
        read = () => input.value.trim()
      }
      const button = document.createElement('button')
      button.type = 'button'
      button.className = 'info-button'
      button.textContent = 'i'
      button.hidden = true
      button.setAttribute('aria-label', 'About ' + (f.label ?? f.key))
      button.title = button.getAttribute('aria-label') as string
      const info = document.createElement('div')
      info.className = 'info-pop'
      info.id = id + '-info'
      info.popover = 'auto'
      button.popoverTargetElement = info
      placeUnder(info, button)
      row.append(button)
      const hint = document.createElement('small')
      hint.className = 'meta-hint'
      hint.textContent = state.choiceErrors[f.key] ?? ''
      hint.dataset.kind = hint.textContent ? 'error' : ''
      cell.append(row, info, hint)
      blockInputs.set(f.key, { field: f, read, info, button, hint })
      return cell
    }),
  )
}

/** What the add-ons said of their blocks' fields. */
function renderBlockInfo() {
  for (const [key, b] of blockInputs) {
    const said = state.addonInfo[key]
    const error = state.choiceErrors[key] || said?.error || ''
    b.hint.textContent = error
    b.hint.dataset.kind = error ? 'error' : ''
    b.info.textContent = error ? '' : (said?.text ?? '')
    b.button.hidden = b.info.textContent === ''
  }
}

let addonInfoTimer: number | undefined
/** Each ask of the add-ons, so an answer for an older state of the
 * details is dropped. */
let addonInfoRound = 0

/** Ask the add-ons again, a moment after the details stop changing. */
function scheduleAddonInfo() {
  if (!state.addons?.fields.some((f) => f.info)) return
  if (addonInfoTimer) window.clearTimeout(addonInfoTimer)
  addonInfoTimer = window.setTimeout(() => {
    addonInfoTimer = undefined
    void askAddonInfo()
  }, 400)
}

/** Ask each add-on what it says of its fields, for the page as the
 * details have it, and show the answers. */
async function askAddonInfo() {
  const doc = state.doc
  if (!doc || !state.addons) return
  const round = ++addonInfoRound
  const fm = currentFrontmatter()
  const answers: Record<string, Info> = {}
  await Promise.all(
    state.addons.fields
      .filter((f) => f.info)
      .map(async (f) => {
        try {
          answers[f.key] = await askInfo(f, doc.slug, fm)
        } catch (err) {
          answers[f.key] = { error: errorMessage(err) }
        }
      }),
  )
  if (round !== addonInfoRound || state.doc?.slug !== doc.slug) return
  state.addonInfo = answers
  renderMailHint()
  renderAccessHint()
  renderBlockInfo()
}

/** Open a pop-over under its i button, inside the window. */
function placeUnder(pop: HTMLElement, button: HTMLElement) {
  pop.addEventListener('toggle', (e) => {
    if ((e as ToggleEvent).newState !== 'open') return
    const r = button.getBoundingClientRect()
    pop.style.top = `${r.bottom + 6}px`
    pop.style.left = `${Math.max(8, Math.min(r.left, window.innerWidth - pop.offsetWidth - 8))}px`
  })
}

/** Show the page's ID, or hide the field when it has none yet: a page
 * from before IDs gets one when it is published. */
function renderID(id: string) {
  el<HTMLInputElement>('fm-id').value = id
  el<HTMLDivElement>('fm-id-field').hidden = id === ''
}

/** Copy the page's ID, for an add-on's configuration or a support
 * question.  Without the clipboard API (a page served over plain HTTP)
 * the ID is selected, for the user to copy. */
async function copyID() {
  const input = el<HTMLInputElement>('fm-id')
  try {
    await navigator.clipboard.writeText(input.value)
    setStatus('ID copied', 'ok')
  } catch {
    input.focus()
    input.select()
    setStatus('the ID is selected: copy it with the keyboard')
  }
}

/** The slug the user wants this page to have. */
function wantedSlug(): string {
  return el<HTMLInputElement>('fm-slug').value.trim()
}

function markDirty(markdown?: string) {
  // A change event that carries exactly the loaded document is not an edit
  // (the editor re-emits it after a programmatic load).
  if (markdown !== undefined && markdown === state.baseline) {
    state.dirty = false
    refreshSidebarMarker()
    return
  }
  state.dirty = true
  refreshSidebarMarker()
  setStatus('unsaved changes')
  scheduleAutosave()
}

// The autosave writes the working copy a moment after the last
// keystroke, so that nothing is lost by closing the tab.  It is not
// committed: the history is for deliberate saves and for what was
// published.
let autosaveTimer: number | undefined
/** The autosave in flight, so a deliberate action can wait for it. */
let autosaveRun: Promise<void> | null = null

function scheduleAutosave() {
  if (autosaveTimer !== undefined) clearTimeout(autosaveTimer)
  autosaveTimer = window.setTimeout(() => {
    autosaveTimer = undefined
    void runAutosave()
  }, AUTOSAVE_DELAY_MS)
}

function runAutosave(): Promise<void> {
  autosaveRun = autosave().finally(() => {
    autosaveRun = null
  })
  return autosaveRun
}

/** Settle the autosave before a deliberate action: the pending one is
 * cancelled, and one in flight is waited for, so the two never send the
 * same etag.  With flush, pending edits are written first, so that what
 * is published is what is on the screen. */
async function settleAutosave(flush: boolean) {
  if (autosaveTimer !== undefined) {
    clearTimeout(autosaveTimer)
    autosaveTimer = undefined
  }
  if (autosaveRun) await autosaveRun
  if (flush && state.dirty) await runAutosave()
}

async function autosave() {
  const doc = state.doc
  if (!doc || state.saving || state.autosaving || !state.dirty) return
  const markdown = currentBody()
  state.autosaving = true
  try {
    const saved = await api.savePage(
      doc.slug,
      currentFrontmatter(),
      markdown,
      doc.etag,
      undefined,
      false,
    )
    // The editor may have moved on while the save was in flight, so only
    // the etag is taken from the answer: the text stays as it is.
    if (state.doc) {
      state.doc.etag = saved.etag
      state.doc.state = saved.state
      if (saved.state) {
        setPageState(state.doc.slug, saved.state)
        // Editing a published page makes it modified: the header and the
        // banner have to say so.
        renderPageState(saved.state)
      }
    }
    state.baseline = markdown
    const current = currentBody()
    state.dirty = current !== markdown
    refreshSidebarMarker()
    if (!state.dirty) setStatus(...outcome('saved', saved.warning))
  } catch (err) {
    if (err instanceof ConflictError) {
      // Somebody else changed the page: the conflict is dealt with when
      // the user saves deliberately, so the autosave steps aside.
      setStatus('the page changed on the server', 'error')
    } else {
      setStatus(errorMessage(err), 'error')
    }
  } finally {
    state.autosaving = false
  }
}

// ------------------------------------------------------------------ actions

async function refreshSidebar() {
  const pages = await api.listPages()
  renderSidebar(pages)
  return pages
}

async function selectPage(slug: string) {
  if (state.dirty) {
    const choice = await showDialog({
      title: 'Discard unsaved changes?',
      body: 'The current page has edits that are not saved.',
      buttons: [
        { label: 'Keep editing', value: 'keep' },
        { label: 'Discard and switch', value: 'discard', kind: 'danger' },
      ],
    })
    if (choice !== 'discard') return
    // A name typed into the author field is one of the edits being
    // discarded: it goes with the rest of them.
    state.authorEdited = false
  }
  try {
    const doc = await api.getPage(slug)
    renderDoc(doc)
    setStatus('', 'info')
    // The last page's outcome is not this page's; one still out says
    // so itself when it ends.
    if (!publishing) showNotice(el<HTMLDivElement>('notice'), null)
    await refreshSidebar()
  } catch (err) {
    setStatus(errorMessage(err), 'error')
  }
}

async function createPage() {
  const values = await showForm({
    title: 'New page',
    submitLabel: 'Create',
    fields: [
      { name: 'title', label: 'Title', placeholder: 'My new page' },
      {
        name: 'slug',
        label: 'Slug (optional)',
        placeholder: 'derived from the title',
        deriveFrom: 'title',
      },
    ],
  })
  if (!values) return
  const title = values.title.trim()
  if (!title) return
  // The slug is optional: leave it empty to derive it from the title.
  const slug = slugify(values.slug ?? '')
  try {
    const doc = await api.createPage(title, slug || undefined)
    renderDoc(doc)
    // The caret goes to the start of the new page, so it can be typed
    // at once.
    editor?.focusStart()
    await refreshSidebar()
    setStatus(`created "${doc.slug}"`, 'ok')
  } catch (err) {
    setStatus(errorMessage(err), 'error')
  }
}

async function savePage() {
  const doc = state.doc
  if (!doc || state.saving) return
  const target = wantedSlug()
  if (target && !validSlug(target)) {
    setStatus(
      'the slug may only contain lowercase letters, digits and dashes',
      'error',
    )
    return
  }
  if (target && target !== doc.slug) {
    const choice = await showDialog({
      title: 'Change the page slug?',
      body:
        `"${doc.slug}" becomes "${target}". The page moves to a new file, ` +
        'its assets move with it, and its address changes.',
      buttons: [
        { label: 'Cancel', value: 'cancel' },
        { label: 'Rename', value: 'rename', kind: 'primary' },
      ],
    })
    if (choice !== 'rename') return
  }
  state.saving = true
  await settleAutosave(false)
  setStatus('saving...')
  try {
    const saved = await api.savePage(
      doc.slug,
      currentFrontmatter(),
      currentBody(),
      doc.etag,
      target && target !== doc.slug ? target : undefined,
      true,
    )
    // Update state in place rather than reloading the document, so the
    // cursor position and undo history survive the save.
    const renamed = saved.slug !== doc.slug
    state.doc = saved
    state.dirty = false
    state.baseline = currentBody()
    state.slugTouched = false
    el<HTMLInputElement>('fm-slug').value = saved.slug
    el<HTMLDivElement>('page-title').textContent =
      saved.frontmatter.title || saved.slug
    refreshSidebarMarker()
    updateToolbarState()
    renderPageState(saved.state ?? 'draft')
    await refreshSidebar()
    const done = renamed ? `renamed to ${saved.slug}` : 'saved'
    setStatus(...outcome(done, saved.warning))
  } catch (err) {
    if (err instanceof ConflictError) {
      handleConflict(err)
    } else {
      setStatus(errorMessage(err), 'error')
    }
  } finally {
    state.saving = false
  }
}

async function handleConflict(err: ConflictError) {
  const current = err.current
  const choice = await showDialog({
    title: 'This page changed on the server',
    body:
      'Someone else saved this page while you were editing it. ' +
      'Reload to take their version, or overwrite the server with yours.',
    buttons: [
      { label: 'Keep editing', value: 'keep' },
      { label: 'Reload their version', value: 'reload' },
      { label: 'Overwrite with mine', value: 'overwrite', kind: 'danger' },
    ],
  })
  if (choice === 'reload' && current) {
    // The server's version is being taken, so a name typed in by hand
    // goes with it.
    state.authorEdited = false
    renderDoc(current)
    setStatus('reloaded the server version', 'ok')
    void refreshSidebar()
    return
  }
  if (choice === 'overwrite' && current) {
    // Take the server's current etag so the next save is accepted, and
    // keep the text in the editor exactly as the user left it.
    state.doc = { ...state.doc!, etag: current.etag }
    await savePage()
    return
  }
  setStatus('conflict: this page changed on the server — reload or overwrite', 'error')
}

// publishing is true while a publish or an unpublish is out: the button
// is disabled and says so, and a second press does nothing.
let publishing = false

async function togglePublish() {
  const doc = state.doc
  if (!doc || publishing) return
  const pageState = doc.state ?? (doc.frontmatter.published ? 'published' : 'draft')
  // A page with changes waiting is published again, which puts them
  // live; a page that is on the site comes off it.
  const toPublish = pageState === 'draft' || pageState === 'modified'
  const button = el<HTMLButtonElement>('btn-publish')
  const notice = el<HTMLDivElement>('notice')
  publishing = true
  button.disabled = true
  button.setAttribute('aria-busy', 'true')
  button.textContent = busyLabel(toPublish)
  const busy = publishBusy(toPublish)
  showNotice(notice, busy)
  setStatus(busy.text)
  try {
    // Publishing takes the working copy as it is on the server, so the
    // edits on the screen are written first.
    await settleAutosave(toPublish)
    const current = state.doc ?? doc
    const res = await api.setPublished(current.slug, toPublish)
    // Another page may have been opened meanwhile: only the page that
    // was published takes the answer.
    if (state.doc?.slug === current.slug) {
      state.doc = afterPublish(state.doc, res)
      renderID(state.doc.frontmatter.id ?? '')
      renderPageState(state.doc.state ?? 'draft')
    }
    showNotice(notice, publishDone(toPublish, res.warning))
    setStatus(...outcome(toPublish ? 'published' : 'unpublished', res.warning))
    await refreshSidebar()
  } catch (err) {
    // The page is as it was: the button goes back to what it offered.
    const now = state.doc
    if (now) renderPageState(now.state ?? (now.frontmatter.published ? 'published' : 'draft'))
    showNotice(notice, publishFailed(toPublish, err))
    setStatus(refusal(err, toPublish ? 'not published' : 'not unpublished'), 'error')
  } finally {
    publishing = false
    button.disabled = false
    button.removeAttribute('aria-busy')
  }
}

// openHistory shows the history of the open page: every commit that
// touched it.  Picking a version shows what it said, and can put it
// back into the working copy.
// Signing out ends the session the authentication service holds, and
// then the editor is reloaded: without a session it cannot do anything,
// so the browser is sent to the login page.
async function signOut() {
  try {
    await api.logout()
  } catch {
    // The browser is sent to the login page either way.
  }
  window.location.reload()
}

async function openHistory() {
  const doc = state.doc
  if (!doc) return
  try {
    const versions = await api.history(doc.slug)
    if (versions.length === 0) {
      setStatus('this page has no history yet', 'error')
      return
    }
    await showHistory({
      title: doc.frontmatter.title || doc.slug,
      versions,
      preview: async (hash) => {
        const v = await api.pageVersion(doc.slug, hash)
        return { title: v.frontmatter.title || v.slug, body: v.body }
      },
      restore: async (hash) => {
        const restored = await api.restore(doc.slug, hash)
        // The restored version brings its own author with it: the name
        // in the field belongs to the version being restored.
        state.authorEdited = false
        renderDoc(restored)
        await refreshSidebar()
        setStatus(...outcome('restored — publish it to put it on the site', restored.warning))
      },
    })
  } catch (err) {
    setStatus(errorMessage(err), 'error')
  }
}

async function deletePage() {
  const doc = state.doc
  if (!doc) return
  const choice = await showDialog({
    title: `Delete "${doc.slug}"?`,
    body: 'The page and its uploaded assets are removed. The change is recorded in git, so it can be restored.',
    buttons: [
      { label: 'Cancel', value: 'cancel' },
      { label: 'Delete', value: 'delete', kind: 'danger' },
    ],
  })
  if (choice !== 'delete') return
  try {
    const res = await api.deletePage(doc.slug)
    state.doc = null
    state.dirty = false
    el<HTMLDivElement>('page-title').textContent = 'No page selected'
    await refreshSidebar()
    setStatus(...outcome('deleted', res.warning))
  } catch (err) {
    setStatus(errorMessage(err), 'error')
  }
}

/** A video's title, which the site shows on its Play button and gives
 * the player.  Empty is an answer; null is a cancel. */
function askVideoTitle(title: string): Promise<string | null> {
  return showPrompt({
    title: 'Video title',
    body: 'The title shows on the page, on the button that plays the video.',
    label: 'Title',
    value: title,
    allowEmpty: true,
  })
}

/** Ask for a video's address and title, and put it in at the cursor:
 * an image whose address is the video's (video.ts).  The form refuses
 * an address that is not a video this site shows. */
async function insertVideo() {
  const allowed = state.site?.video ?? []
  const values = await showForm({
    title: 'Video',
    body: 'Paste the address of the video. The page shows a button that plays it; nothing loads from the provider until a reader presses it.',
    fields: [
      { name: 'address', label: 'Address', placeholder: 'https://www.youtube.com/watch?v=…' },
      { name: 'title', label: 'Title' },
    ],
    submitLabel: 'Insert',
    validate: (v) => videoProblem(v.address, allowed),
  })
  if (!values) return
  const address = values.address.trim()
  const title = values.title.replace(/[\r\n]+/g, ' ').trim()
  if (state.markdownView && source) {
    // A paragraph of its own, as in the formatted editor.
    const before = source.value.slice(0, source.selectionStart)
    const after = source.value.slice(source.selectionEnd)
    const lead = before === '' || before.endsWith('\n\n') ? '' : before.endsWith('\n') ? '\n' : '\n\n'
    const tail = after.startsWith('\n\n') ? '' : after.startsWith('\n') ? '\n' : '\n\n'
    const { text, caret } = insertAt(source.value, source.selectionStart, source.selectionEnd, lead + imageMarkdown(address, title) + tail)
    source.value = text
    source.setSelectionRange(caret, caret)
    markDirty(text)
    source.focus()
  } else {
    editor?.insertVideo(address, title)
    markDirty()
  }
}

/** Ask for an image's alt text: what it shows, for someone who cannot
 * see it.  Empty is an answer (an image that is only decoration); null
 * is a cancel. */
function askAlt(alt: string): Promise<string | null> {
  return showPrompt({
    title: 'Image description',
    body: 'Say what the image shows, for someone who cannot see it. Leave it empty if the image is only decoration.',
    label: 'Alt text',
    value: alt,
    allowEmpty: true,
  })
}

async function uploadImage(file: File) {
  const doc = state.doc
  if (!doc) return
  try {
    setStatus('uploading image...')
    const { path, warning } = await api.uploadAsset(doc.slug, file)
    // The file's name is not a description: ask for one.  A cancel
    // still puts the image in, with none.
    const alt = (await askAlt('')) ?? ''
    if (state.markdownView && source) {
      const { text, caret } = insertAt(
        source.value,
        source.selectionStart,
        source.selectionEnd,
        imageMarkdown(path, alt),
      )
      source.value = text
      source.setSelectionRange(caret, caret)
      markDirty(text)
    } else {
      editor?.insertImage(path, alt)
    }
    setStatus(...outcome(`image uploaded: ${path}`, warning))
  } catch (err) {
    setStatus(errorMessage(err), 'error')
  }
}

function errorMessage(err: unknown): string {
  if (err instanceof ApiError) return err.message
  if (err instanceof Error) return err.message
  return String(err)
}

// renderPageState shows where the open page's content lives: on the
// site, waiting to be published, or not on the site at all.
function renderPageState(pageState: string) {
  const published = pageState === 'published' || pageState === 'modified'
  const modified = pageState === 'modified'
  const label = el<HTMLSpanElement>('published-state')
  label.textContent = modified ? 'published (changed)' : published ? 'published' : 'draft'
  label.dataset.published = String(published)
  label.dataset.state = pageState
  const button = el<HTMLButtonElement>('btn-publish')
  button.textContent = modified ? 'Publish changes' : published ? 'Unpublish' : 'Publish'
  renderControls(pageState)
  const banner = el<HTMLDivElement>('draft-banner')
  if (modified) {
    banner.textContent =
      'This page is on the site, and these changes are not. Publish them to put them live.'
    banner.hidden = false
  } else {
    banner.hidden = true
  }
}

// renderControls offers only what the role may do with a page in this
// state.  The server refuses the rest with a 403 regardless.
function renderControls(pageState: string) {
  const c = controlsFor(state.may, pageState)
  el<HTMLButtonElement>('btn-publish').hidden = !c.publish
  el<HTMLButtonElement>('btn-delete').hidden = !c.delete
  const slug = el<HTMLInputElement>('fm-slug')
  slug.readOnly = !c.rename
  slug.title = c.rename ? '' : 'Your role may not rename this page'
}

/** What a page's state means, in words. */
function stateLabel(state: string): string {
  switch (state) {
    case 'published':
      return 'published'
    case 'modified':
      return 'published, with changes that are not on the site yet'
    default:
      return 'draft: not on the site yet'
  }
}

// -------------------------------------------------------------------- wiring

// Icons for the toolbar buttons whose meaning is not obvious from a
// couple of letters. Everything else stays as a short label.
const svg = (paths: string): string =>
  `<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" ` +
  `stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${paths}</svg>`

const ICONS: Partial<Record<ToolbarCommand, string>> = {
  // bulleted list
  bulletList: svg(
    '<line x1="9" y1="6" x2="21" y2="6"/><line x1="9" y1="12" x2="21" y2="12"/>' +
      '<line x1="9" y1="18" x2="21" y2="18"/>' +
      '<circle cx="4.5" cy="6" r="1" fill="currentColor" stroke="none"/>' +
      '<circle cx="4.5" cy="12" r="1" fill="currentColor" stroke="none"/>' +
      '<circle cx="4.5" cy="18" r="1" fill="currentColor" stroke="none"/>',
  ),
  // numbered list
  orderedList: svg(
    '<line x1="10" y1="6" x2="21" y2="6"/><line x1="10" y1="12" x2="21" y2="12"/>' +
      '<line x1="10" y1="18" x2="21" y2="18"/>' +
      '<path d="M4 6h1v4"/><path d="M4 10h2"/>' +
      '<path d="M6 18H4c0-1 2-2 2-3s-1-1.5-2-1"/>',
  ),
}

const TOOLBAR: Array<[ToolbarCommand, string, string]> = [
  ['bold', 'B', 'Bold'],
  ['italic', 'I', 'Italic'],
  ['strike', 'S', 'Strikethrough'],
  ['code', '<>', 'Inline code'],
  ['h1', 'H1', 'Heading 1'],
  ['h2', 'H2', 'Heading 2'],
  ['h3', 'H3', 'Heading 3'],
  ['h4', 'H4', 'Heading 4'],
  ['paragraph', 'P', 'Paragraph'],
  ['bulletList', 'UL', 'Bullet list'],
  ['orderedList', 'OL', 'Ordered list'],
  ['blockquote', '”', 'Blockquote'],
  ['codeBlock', '```', 'Code block'],
  ['hr', '—', 'Thematic break'],
  ['link', 'Link', 'Link'],
  ['image', 'Image', 'Insert image'],
  ['video', 'Video', 'Insert a video'],
]

function buildToolbar() {
  const bar = el<HTMLDivElement>('toolbar')
  bar.replaceChildren()
  toolbarButtons.clear()
  for (const [cmd, label, title] of TOOLBAR) {
    const btn = document.createElement('button')
    btn.type = 'button'
    const icon = ICONS[cmd]
    if (icon) {
      btn.innerHTML = icon
      btn.setAttribute('aria-label', title)
    } else {
      btn.textContent = label
    }
    btn.title = title
    btn.dataset.cmd = cmd
    btn.addEventListener('click', async () => {
      if (cmd === 'link') {
        const href = await showPrompt({
          title: 'Link',
          label: 'URL (empty removes the link)',
          value: editor?.getLink() ?? '',
          placeholder: 'https://',
        })
        if (href === null) return
        editor?.setLink(href)
      } else if (cmd === 'image') {
        el<HTMLInputElement>('image-input').click()
      } else if (cmd === 'video') {
        await insertVideo()
        return
      } else {
        editor?.run(cmd)
      }
      markDirty()
      updateToolbarState()
    })
    toolbarButtons.set(cmd, btn)
    bar.append(btn)
  }
  // The view switch is not a format: it sits apart, at the end.
  const view = document.createElement('button')
  view.type = 'button'
  view.id = 'btn-view'
  view.className = 'toolbar-view'
  view.textContent = 'Markdown'
  view.title = 'Show the page as Markdown'
  view.setAttribute('aria-pressed', 'false')
  view.addEventListener('click', () => setMarkdownView(!state.markdownView))
  bar.append(view)
}

/** Switch between the formatted editor and the Markdown view.
 *
 * Into the Markdown view, the text box gets the body as it stands.  Out
 * of it, the formatted editor is loaded with what the text box holds,
 * as a load and not an edit, so switching back and forth is not a
 * change by itself; the formatted editor's undo history starts again
 * from there. */
function setMarkdownView(on: boolean) {
  if (!source || !editor || on === state.markdownView) return
  if (on) {
    source.value = editor.getMarkdown()
  } else {
    const text = source.value
    const canonical = editor.load(text)
    // The formatted editor writes its own form of the same text: a page
    // that had no edits still has none.
    if (!state.dirty) state.baseline = canonical
  }
  state.markdownView = on
  saveView(on ? 'markdown' : 'formatted')
  // The formatted editor reports an edit a moment after the keystroke,
  // and that report is dropped in the Markdown view: an edit made just
  // before the switch is caught here instead.
  if (on) markDirty(source.value)
  renderView()
  if (on) source.focus()
  else editor.focusStart()
}

/** Show the view that is chosen, and the toolbar that goes with it. */
function renderView() {
  const on = state.markdownView
  el<HTMLDivElement>('editor').classList.toggle('markdown-view', on)
  if (source) source.hidden = !on
  const view = document.getElementById('btn-view')
  if (view) {
    view.classList.toggle('active', on)
    view.setAttribute('aria-pressed', String(on))
    view.title = on ? 'Show the page formatted' : 'Show the page as Markdown'
  }
  // The formatting buttons work on the formatted editor; an image is
  // uploaded and written into either.
  for (const [cmd, btn] of toolbarButtons) btn.disabled = on && cmd !== 'image' && cmd !== 'video'
  updateToolbarState()
}

/** Highlight the toolbar buttons that apply at the caret, so the current
 * block type (blockquote, code block, list, heading) is visible. */
function updateToolbarState(active?: Set<ToolbarCommand>) {
  const commands = state.markdownView
    ? new Set<ToolbarCommand>()
    : active ?? editor?.getActiveCommands() ?? new Set<ToolbarCommand>()
  for (const [cmd, btn] of toolbarButtons) {
    btn.classList.toggle('active', commands.has(cmd))
  }
}

async function main() {
  buildToolbar()

  editor = await createEditor(el<HTMLDivElement>('editor'), (markdown) => {
    // In the Markdown view the formatted editor is not shown, and what
    // it holds is not the page.
    if (!state.markdownView) markDirty(markdown)
  })
  editor.onSelectionChange((commands) => updateToolbarState(commands))
  editor.onImageClick(async (alt, src) => {
    const text = parseVideo(src) ? await askVideoTitle(alt) : await askAlt(alt)
    if (text === null || text === alt) return
    if (editor?.setImageAlt(text)) markDirty()
  })

  // The Markdown view's text box, in the editor's place, so the zoom
  // and the scrolling are the same.
  source = document.createElement('textarea')
  source.id = 'source'
  source.spellcheck = true
  source.hidden = true
  source.setAttribute('aria-label', 'The page, as Markdown')
  source.addEventListener('input', () => markDirty(source!.value))
  el<HTMLDivElement>('editor').append(source)
  if (loadView() === 'markdown') {
    state.markdownView = true
    renderView()
  }

  // The width of the page list and the size of the page are the
  // reader's own, so they are remembered in the browser.
  setupSidebarResize(
    el<HTMLElement>('layout'),
    el<HTMLElement>('sidebar'),
    el<HTMLElement>('sidebar-resize'),
  )
  // Where the page details sit, and whether they are shown.
  setupDetails(el<HTMLElement>('workspace'), {
    toggle: el<HTMLButtonElement>('btn-details-toggle'),
    move: el<HTMLButtonElement>('btn-details-move'),
    fields: el<HTMLElement>('meta-fields'),
  })
  // Put away, the whole header brings them back: at the side it is a
  // narrow strip, and the button alone would be a small target.
  el<HTMLElement>('meta-head').addEventListener('click', (e) => {
    const button = (e.target as HTMLElement).closest('button')
    if (button && button.id !== 'meta-attention') return
    showDetails(el<HTMLElement>('workspace'), el<HTMLButtonElement>('btn-details-toggle'))
  })
  setupZoom(el<HTMLElement>('editor'), {
    out: el<HTMLButtonElement>('btn-zoom-out'),
    in: el<HTMLButtonElement>('btn-zoom-in'),
    label: el<HTMLElement>('zoom-level'),
  })

  el<HTMLButtonElement>('btn-save').addEventListener('click', () => void savePage())
  el<HTMLButtonElement>('btn-publish').addEventListener('click', () => void togglePublish())
  setupNotice(el<HTMLDivElement>('notice'))
  // The page type's description, whether it is mailed and who can read
  // it open under their i buttons.
  for (const [pop, button] of [
    ['fm-template-info', 'btn-type-info'],
    ['fm-mail-info', 'btn-mail-info'],
    ['fm-access-info', 'btn-access-info'],
  ]) {
    placeUnder(el<HTMLElement>(pop), el<HTMLButtonElement>(button))
  }
  el<HTMLButtonElement>('btn-delete').addEventListener('click', () => void deletePage())
  el<HTMLButtonElement>('btn-new').addEventListener('click', () => void createPage())
  const searchInput = el<HTMLInputElement>('search-input')
  searchInput.addEventListener('input', () => {
    if (searchTimer) window.clearTimeout(searchTimer)
    searchTimer = window.setTimeout(() => {
      searchTimer = undefined
      showSearchResults(searchInput.value)
    }, 200)
  })
  searchInput.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') {
      searchInput.value = ''
      showSearchResults('')
      searchInput.blur()
    }
  })

  for (const id of ['filter-state', 'filter-author', 'filter-tag', 'filter-access']) {
    el<HTMLSelectElement>(id).addEventListener('change', () => chooseFilter(readFilter()))
  }
  el<HTMLButtonElement>('filter-clear').addEventListener('click', () =>
    chooseFilter({ state: 'all', author: '', tag: '', access: '' }),
  )

  el<HTMLButtonElement>('btn-copy-id').addEventListener('click', () => void copyID())

  el<HTMLButtonElement>('btn-history').addEventListener('click', () => void openHistory())
  el<HTMLButtonElement>('btn-reload').addEventListener('click', () => {
    // The theme may have changed under the editor: read it again too.
    void loadTheme().then(() => {
      if (state.doc) void selectPage(state.doc.slug)
    })
  })

  for (const id of ['fm-title', 'fm-description', 'fm-author', 'fm-date', 'fm-template', 'fm-tags']) {
    el<HTMLInputElement>(id).addEventListener('input', () => markDirty())
  }
  el<HTMLSelectElement>('fm-template').addEventListener('change', () => renderTypeHint())
  el<HTMLInputElement>('fm-tags').addEventListener('input', () => renderMailHint())
  // What the add-ons say depends on the whole of the details: asked
  // again after any change to them.
  el<HTMLElement>('meta').addEventListener('input', () => scheduleAddonInfo())
  el<HTMLElement>('meta').addEventListener('change', () => scheduleAddonInfo())

  // A name typed into the author field is the author's own: the name of
  // the person signed in must not come back over it.
  el<HTMLInputElement>('fm-author').addEventListener('input', () => {
    state.authorEdited = true
  })

  // The slug follows the title until the user types in it; after that it
  // is theirs to control. Clearing it hands it back to the title.
  el<HTMLInputElement>('fm-title').addEventListener('input', () => {
    if (state.slugTouched) return
    // A role that may not rename the page keeps its slug: following the
    // title would turn the next save into a rename the server refuses.
    if (!controlsFor(state.may, state.doc?.state).rename) return
    el<HTMLInputElement>('fm-slug').value = slugify(el<HTMLInputElement>('fm-title').value)
  })
  el<HTMLInputElement>('fm-slug').addEventListener('input', () => {
    state.slugTouched = el<HTMLInputElement>('fm-slug').value.trim() !== ''
  })

  el<HTMLInputElement>('image-input').addEventListener('change', (ev) => {
    const input = ev.target as HTMLInputElement
    const file = input.files?.[0]
    if (file) void uploadImage(file)
    input.value = ''
  })

  window.addEventListener('beforeunload', (ev) => {
    if (state.dirty) {
      ev.preventDefault()
      ev.returnValue = ''
    }
  })

  // The version of the server, shown in the message bar under the
  // editor, and the name of the user, shown at the foot of the
  // sidebar.  The name is also the author a page gets when
  // it names nobody, so it is waited for before the first page is
  // opened: otherwise the author field would be filled with nothing.
  api
    .serverVersion()
    .then((v) => {
      el<HTMLSpanElement>('app-version').textContent = `scribe ${v.version}`
    })
    .catch(() => {})
  const me = await api.me().catch(() => null)
  if (me) {
    state.user = me.user
    state.may = mayFrom(me)
    const name = me.role && me.role !== 'publisher' ? `${me.user} (${me.role})` : me.user
    const holder = el<HTMLSpanElement>('app-user')
    const account = accountPath()
    if (account) {
      // A new tab, so the open page and anything unsaved stay put.
      const link = document.createElement('a')
      link.href = account
      link.target = '_blank'
      link.rel = 'noopener'
      link.title = 'Your account'
      link.textContent = name
      holder.replaceChildren(link)
    } else {
      holder.textContent = name
    }
    renderControls(state.doc?.state ?? 'draft')
    const out = el<HTMLButtonElement>('btn-logout')
    out.hidden = false
    out.addEventListener('click', () => void signOut())
  }

  // The theme's page types, for the menu.  A theme that does not load
  // does not stop the editor: the reason is shown under the menu.
  await loadTheme()

  try {
    const pages = await refreshSidebar()
    if (pages.length > 0) {
      // The first page the remembered filter shows, if it shows any.
      await selectPage((shownPages()[0] ?? pages[0]).slug)
    } else {
      setStatus('no pages yet — create one with "New page"')
    }
  } catch (err) {
    setStatus(errorMessage(err), 'error')
  }
}

void main()
