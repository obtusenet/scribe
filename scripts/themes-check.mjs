// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// themes-check.mjs: look at the sites the shipped themes build, in a
// headless browser.
//
//   node scripts/themes-check.mjs SITES [SHOTS]
//
// SITES holds one built site per theme (go test ./internal/build -run
// TestExampleThemes -themes-out SITES writes them).  Each site is served
// over HTTP and its pages are opened at a phone's, a tablet's and a
// desktop's width, in light and dark, and printed.  It fails when:
//
//   - the page scrolls sideways;
//   - a request goes anywhere but the site;
//   - text or links are below 4.5:1 contrast with the background;
//   - the colour scheme toggle does not switch, or is not remembered;
//   - with JavaScript off, the page is empty or the toggle shows, or a
//     membership page lacks the theme's links to signet and the site;
//   - on a site with the members' add-on, one of its pages is not
//     filled, or does not send the member service what it should (the
//     service is stubbed; its script, populi's, is served as the
//     service would); the pages have the add-on's words, the license
//     the example's.  The script is read from a populi checkout,
//     POPULI_SRC (../populi by default); without one the sites with the
//     add-on are skipped, and the check says so.
//
// SHOTS, when given, receives a screenshot of each page at each width
// and scheme, to be looked at.
//
// Playwright is not a dependency of scribe: set PLAYWRIGHT to its
// index.mjs, or have it where node can import it.

import http from 'node:http'
import fs from 'node:fs'
import path from 'node:path'

const [sites, shots] = process.argv.slice(2)
if (!sites) {
  console.error('usage: node scripts/themes-check.mjs SITES [SHOTS]')
  process.exit(2)
}
let playwright
try {
  playwright = await import(process.env.PLAYWRIGHT || 'playwright')
} catch {
  console.error('themes-check: Playwright is not installed; set PLAYWRIGHT to its index.mjs')
  process.exit(2)
}
const { chromium } = playwright.default ?? playwright

const TYPES = { '.html': 'text/html; charset=utf-8', '.css': 'text/css', '.js': 'text/javascript',
  '.png': 'image/png', '.xml': 'application/xml', '.json': 'application/json', '.svg': 'image/svg+xml' }

const POPULI_SRC = process.env.POPULI_SRC || new URL('../../populi', import.meta.url).pathname
const MEMBERS_JS = path.join(POPULI_SRC, 'internal/members/static/members.js')
const HAVE_MEMBERS_JS = fs.existsSync(MEMBERS_JS)
if (!HAVE_MEMBERS_JS) console.log(`themes-check: no populi checkout at ${POPULI_SRC} (POPULI_SRC): the sites with the members' add-on are skipped`)

function serve(root) {
  const server = http.createServer((req, res) => {
    let p = decodeURIComponent(new URL(req.url, 'http://x').pathname)
    if (p.endsWith('/')) p += 'index.html'
    // The members' script is the member service's, not the site's.
    const file = p === '/membership/members.js' ? MEMBERS_JS : path.join(root, path.normalize(p))
    if ((file !== MEMBERS_JS && !file.startsWith(root)) || !fs.existsSync(file) || fs.statSync(file).isDirectory()) {
      res.writeHead(404).end('not found')
      return
    }
    res.writeHead(200, { 'Content-Type': TYPES[path.extname(file)] ?? 'application/octet-stream' })
    res.end(req.method === 'HEAD' ? undefined : fs.readFileSync(file))
  })
  return new Promise((resolve) => server.listen(0, '127.0.0.1', () => resolve(server)))
}

const WIDTHS = [[360, 740], [768, 1024], [1280, 900]]

// The member service, stubbed, for the membership pages of a site with
// the members' add-on (its members.js): each page is shown in the state it is most
// for, unless state() says another.  Changes are recorded in posts and
// answered as the service would.
const LEVELS = [{ name: 'basic', label: 'Basic members', paid: false }, { name: 'vip', label: 'VIP', paid: true }]
const LICENSE = { url: '/license.html', version: '2026-11-01T10:00:00Z' }
const MEMBER = { name: 'Ann Example', level: 'basic', state: 'active', since: '2026-11-02T09:00:00Z', mail: false, license: true }
// A member's add-ons: one that works, one with nothing for this member
// (404: its section is left out), one that is down.
const ADDONS = [
  { name: 'comments', label: 'Comments', settings: '/scholia/api/settings' },
  { name: 'forum', label: 'Forum', settings: '/forum/api/settings' },
  { name: 'shop', label: 'Shop', settings: '/shop/api/settings' },
]
const COMMENT_SETTINGS = { title: 'Comments', note: 'How the comments treat you.', settings: [
  { key: 'replies', label: 'Mail me replies to my comments', type: 'boolean', value: false },
  { key: 'order', label: 'Show comments', type: 'choice', value: 'new', choices: [{ value: 'new', label: 'Newest first' }, { value: 'old', label: 'Oldest first' }] },
  { key: 'signature', label: 'Signature', type: 'text', value: 'Ann', max: 40 },
] }
const STATES = {
  out: { signed_in: false, member: null },
  joining: { signed_in: true, email: 'ann@example.com', member: null },
  member: { signed_in: true, email: 'ann@example.com', member: MEMBER, addons: ADDONS },
  relicense: { signed_in: true, email: 'ann@example.com', member: { ...MEMBER, license: false } },
  bounced: { signed_in: true, email: 'ann@example.com', member: { ...MEMBER, mail: true, mail_state: 'bounced', mail_state_at: '2026-12-01T09:00:00Z' } },
  // populi 0.2.0: a member who chose a paid level and has not paid: the
  // account page lists the paid levels with their prices.
  paying: { signed_in: true, email: 'ann@example.com', payments: 'stripe', member: { ...MEMBER, chosen: 'vip' } },
}
// Two paid levels, with descriptions as long as Stripe's real ones.
const PAID_LEVELS = [...LEVELS, { name: 'patron', label: 'Patron', paid: true }]
const PRICES = { prices: [
  { level: 'vip', amount: 500, currency: 'usd', interval: 'month', description: 'Every members post, the monthly kit walkthrough video, and early sign-up for classes.' },
  { level: 'patron', amount: 2500, currency: 'usd', interval: 'month', description: 'Everything VIP has, a printed project card each month, and a seat at the quarterly crop.' },
] }
const PAGE_STATES = { 'signin.html': 'joining', 'signout.html': 'member', 'account.html': 'member', 'subscribe.html': 'member', 'license.html': 'relicense' }
const MEMBER_PAGES = Object.keys(PAGE_STATES)
async function stubMembers(ctx, origin, opts = {}) {
  const posts = []
  await ctx.route(`${origin}/membership/api/**`, (route) => {
    const req = route.request()
    const what = new URL(req.url()).pathname.replace('/membership/api/', '')
    if (req.method() === 'POST') {
      posts.push({ what, body: JSON.parse(req.postData() || '{}') })
      return route.fulfill({ status: 200, contentType: 'application/json', body: '{"ok":true}' })
    }
    if (opts.down) return route.fulfill({ status: 503, contentType: 'application/json', body: '{"error":"down"}' })
    const from = path.basename(new URL(req.headers().referer || origin).pathname)
    const state = (opts.state && opts.state()) || PAGE_STATES[from] || 'out'
    if (what === 'prices') return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(state === 'paying' ? PRICES : { prices: [] }) })
    return route.fulfill({ status: 200, contentType: 'application/json',
      body: JSON.stringify({ ...STATES[state], levels: state === 'paying' ? PAID_LEVELS : LEVELS, license: LICENSE }) })
  })
  await ctx.route(`${origin}/scholia/api/settings`, (route) => {
    const req = route.request()
    if (req.method() === 'POST') {
      posts.push({ what: 'comments', body: JSON.parse(req.postData() || '{}') })
      return route.fulfill({ status: 200, contentType: 'application/json', body: '{"ok":true}' })
    }
    return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(COMMENT_SETTINGS) })
  })
  await ctx.route(`${origin}/forum/api/settings`, (route) => route.fulfill({ status: 404, contentType: 'application/json', body: '{"error":"no"}' }))
  await ctx.route(`${origin}/shop/api/settings`, (route) => route.fulfill({ status: 502, body: 'bad gateway' }))
  await ctx.route(`${origin}/account/logout`, (route) => {
    posts.push({ what: 'logout', method: route.request().method() })
    return route.fulfill({ status: 200, contentType: 'application/json', body: '{"success":true}' })
  })
  return posts
}
const failures = []
const fail = (msg) => { failures.push(msg); console.log('  FAIL ' + msg) }

// The contrast of the text and the links with what is behind them.
const contrastProbe = () => {
  const parse = (c) => {
    const m = c.match(/[\d.]+/g)
    return m ? m.map(Number) : [0, 0, 0, 0]
  }
  const lum = ([r, g, b]) => {
    const f = (v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4 }
    return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b)
  }
  const bgOf = (el) => {
    for (let e = el; e; e = e.parentElement) {
      const c = parse(getComputedStyle(e).backgroundColor)
      if (c.length < 4 || c[3] > 0.5) return c
    }
    return parse(getComputedStyle(document.body).backgroundColor)
  }
  const worst = []
  const els = document.querySelectorAll('body p, body li, body a, body h1, body h2, body h3, body time, body td, body th, body figcaption, body button, body summary')
  for (const el of els) {
    if (!el.offsetParent && el.tagName !== 'BODY') continue
    if (!el.textContent.trim()) continue
    const st = getComputedStyle(el)
    if (st.visibility === 'hidden' || Number(st.opacity) === 0) continue
    const fg = parse(st.color)
    const bg = bgOf(el)
    const a = lum(fg), b = lum(bg)
    const ratio = (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05)
    const size = parseFloat(st.fontSize)
    const large = size >= 24 || (size >= 18.66 && Number(st.fontWeight) >= 700)
    if (ratio < (large ? 3 : 4.5)) worst.push(`${el.tagName.toLowerCase()} "${el.textContent.trim().slice(0, 30)}" ${ratio.toFixed(2)}`)
  }
  return worst.slice(0, 5)
}

const browser = await chromium.launch()
for (const theme of fs.readdirSync(sites).sort()) {
  const root = path.resolve(sites, theme)
  if (!fs.existsSync(path.join(root, 'index.html'))) continue
  const server = await serve(root)
  const origin = `http://127.0.0.1:${server.address().port}`
  // <theme>-levels is the sample site with membership levels: the
  // survey is a page for basic members, in members/ and not at the root,
  // and listed with the rest, marked.
  const base = theme.replace(/-levels$/, '')
  const levels = base !== theme
  if (levels && !HAVE_MEMBERS_JS) {
    server.close()
    continue
  }
  const survey = levels ? 'members/harbour-survey.html' : 'harbour-survey.html'
  const pages = ['index.html', ...fs.readdirSync(root).filter((f) => f.endsWith('.html') && f !== 'index.html').sort()]
  const tagDir = path.join(root, 'tags')
  if (fs.existsSync(tagDir)) pages.push('tags/' + fs.readdirSync(tagDir).sort()[0])
  if (levels) pages.push(survey)
  console.log(`${theme}: ${pages.length} pages`)

  for (const scheme of ['light', 'dark']) {
    for (const [width, height] of WIDTHS) {
      const ctx = await browser.newContext({ viewport: { width, height }, colorScheme: scheme })
      if (levels) await stubMembers(ctx, origin)
      const page = await ctx.newPage()
      page.on('request', (r) => {
        if (!r.url().startsWith(origin) && !r.url().startsWith('data:')) fail(`${theme}: a request to ${r.url()}`)
      })
      page.on('pageerror', (e) => fail(`${theme}: script error: ${e.message}`))
      for (const p of pages) {
        await page.goto(`${origin}/${p}`)
        const where = `${theme} ${p} ${width}px ${scheme}`
        if (levels && MEMBER_PAGES.includes(p)) {
          await page.locator('#membership[data-filled]').waitFor({ timeout: 3000 })
            .catch(() => fail(`${where}: the membership box is not filled`))
        }
        const wide = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
        if (wide > 1) fail(`${where}: scrolls sideways by ${wide}px`)
        // An image wider than the window (the survey's is 2400px) is kept
        // within it, even where something hides the overflow.
        const spill = await page.evaluate(() => [...document.images]
          .filter((i) => i.getBoundingClientRect().width > 0 && i.getBoundingClientRect().right > window.innerWidth + 1)
          .map((i) => `${i.getAttribute('src')} ${Math.round(i.getBoundingClientRect().right)}px`))
        if (spill.length) fail(`${where}: an image runs past the window: ${spill.join('; ')}`)
        const low = await page.evaluate(contrastProbe)
        if (low.length) fail(`${where}: low contrast: ${low.join('; ')}`)
        if (shots) {
          const dir = path.join(shots, theme)
          fs.mkdirSync(dir, { recursive: true })
          await page.screenshot({ path: path.join(dir, `${p.replaceAll('/', '-')}-${width}-${scheme}.png`), fullPage: true })
        }
      }
      await ctx.close()
    }
  }

  // The paid levels on the account page (populi 0.2.0): every button
  // inside the box, and, where there is room for two columns, all as
  // wide as each other; nothing scrolls sideways; the text is readable.
  if (levels) {
    for (const scheme of ['light', 'dark']) {
      for (const [width, height] of WIDTHS) {
        const where = `${theme} account.html paid levels ${width}px ${scheme}`
        const ctx = await browser.newContext({ viewport: { width, height }, colorScheme: scheme })
        await stubMembers(ctx, origin, { state: () => 'paying' })
        const page = await ctx.newPage()
        page.on('pageerror', (e) => fail(`${where}: script error: ${e.message}`))
        await page.goto(`${origin}/account.html`)
        const rows = page.locator('#membership .membership-prices li')
        await rows.nth(1).waitFor({ timeout: 3000 }).catch(() => fail(`${where}: the paid levels are not listed`))
        const box = await page.evaluate(() => {
          const list = document.querySelector('#membership .membership-prices')
          if (!list) return null
          const r = (e) => e.getBoundingClientRect()
          return {
            list: r(list).right,
            box: r(document.getElementById('membership')).right,
            buttons: [...list.querySelectorAll('.membership-button')].map((b) => ({ right: r(b).right, width: Math.round(r(b).width) })),
            described: list.querySelectorAll('.membership-description').length,
          }
        })
        if (box) {
          for (const b of box.buttons) {
            if (b.right > box.list + 1 || b.right > box.box + 1) fail(`${where}: a button runs out of the box (${Math.round(b.right)}px, the box ends at ${Math.round(Math.min(box.list, box.box))}px)`)
          }
          if (width > 480 && new Set(box.buttons.map((b) => b.width)).size > 1) fail(`${where}: the buttons are not as wide as each other: ${box.buttons.map((b) => b.width).join(', ')}px`)
          if (box.described !== 2) fail(`${where}: ${box.described} descriptions, want 2`)
        }
        const wide = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
        if (wide > 1) fail(`${where}: scrolls sideways by ${wide}px`)
        const low = await page.evaluate(contrastProbe)
        if (low.length) fail(`${where}: low contrast: ${low.join('; ')}`)
        if (shots) {
          const dir = path.join(shots, theme)
          fs.mkdirSync(dir, { recursive: true })
          await page.screenshot({ path: path.join(dir, `account-paid-${width}-${scheme}.png`), fullPage: true })
        }
        await ctx.close()
      }
    }
  }

  // The toggle: it switches, and the choice is remembered.
  {
    const ctx = await browser.newContext({ colorScheme: 'light' })
    const page = await ctx.newPage()
    await page.goto(`${origin}/index.html`)
    const toggle = page.locator('[data-theme-toggle]')
    if (base === 'basic') {
      // basic follows the system only.
      if (await toggle.count()) fail('basic: has a toggle')
    } else if (!(await toggle.isVisible())) {
      fail(`${theme}: the toggle is not shown`)
    } else {
      const bg = () => page.evaluate(() => getComputedStyle(document.body).backgroundColor)
      const before = await bg()
      await toggle.click() // light
      await toggle.click() // dark
      const dark = await bg()
      if (dark === before) fail(`${theme}: the toggle does not change the colours`)
      await page.reload()
      if ((await page.evaluate(() => document.documentElement.dataset.theme)) !== 'dark' || (await bg()) !== dark) {
        fail(`${theme}: the toggle's choice is not remembered`)
      }
      await toggle.click() // back to the system
      await page.reload()
      if ((await bg()) !== before) fail(`${theme}: going back to the system does not`)
    }
    // Printed.
    if (shots) {
      await page.emulateMedia({ media: 'print' })
      await page.goto(`${origin}/${survey}`)
      await page.screenshot({ path: path.join(shots, theme, 'print-harbour-survey.png'), fullPage: true })
    }
    await ctx.close()
  }

  // The video: a Play button, and nothing from the provider until it is
  // pressed (the pages above, which fail any request elsewhere, are
  // that check); pressed, the player takes its place.  The player's
  // request is answered here, so nothing leaves the machine.
  {
    const ctx = await browser.newContext()
    const page = await ctx.newPage()
    const asked = []
    await ctx.route(/^https:\/\/(www\.youtube-nocookie\.com|player\.vimeo\.com)\//, (route) => {
      asked.push(route.request().url())
      return route.fulfill({ status: 200, contentType: 'text/html', body: '<!doctype html><title>player</title>' })
    })
    await page.goto(`${origin}/${survey}`)
    const play = page.locator('figure.video .video-play')
    if (!(await play.isVisible())) fail(`${theme}: the video has no Play button`)
    else {
      const box = await play.boundingBox()
      if (box && Math.abs(box.width / box.height - 16 / 9) > 0.05) fail(`${theme}: the Play box is not 16:9 (${box.width}x${box.height})`)
      if (asked.length) fail(`${theme}: the player was fetched before Play: ${asked[0]}`)
      await play.click()
      const frame = page.locator('figure.video iframe')
      await frame.waitFor({ timeout: 3000 }).catch(() => {})
      const src = (await frame.count()) ? await frame.getAttribute('src') : ''
      if (src !== 'https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ?start=12&autoplay=1') fail(`${theme}: after Play, the player is ${src || 'not there'}`)
      if ((await frame.count()) && !(await frame.getAttribute('title'))) fail(`${theme}: the player has no title`)
    }
    await ctx.close()
  }

  // The search box: hidden while the site has no index (checked above
  // with JavaScript off, and here with it on), shown and working once
  // the post-build-search-index hook has written one.
  if (base !== 'basic') {
    const ctx = await browser.newContext()
    const page = await ctx.newPage()
    await page.goto(`${origin}/index.html`)
    await page.waitForTimeout(300)
    if (await page.locator('[data-search]').isVisible()) fail(`${theme}: the search box shows with no index`)
    // One index, at the root; with members, a members page is in it by
    // its title and description, marked.
    const index = path.join(root, 'search-index.json')
    fs.writeFileSync(index, JSON.stringify([
      levels ? { url: `/${survey}`, title: 'What the harbour survey found', text: 'soundings along the east quay', members: true }
        : { url: `/${survey}`, title: 'What the harbour survey found', text: 'soundings along the east quay' },
      { url: '/about.html', title: 'About these notes', text: 'field notes' },
    ]))
    await page.goto(`${origin}/index.html`)
    const box = page.locator('[data-search]')
    await box.waitFor({ state: 'visible', timeout: 3000 }).catch(() => fail(`${theme}: the search box does not show with an index`))
    if (await box.isVisible()) {
      await page.fill('[data-site-search]', 'quay')
      const hit = page.locator('[data-site-search-results] a')
      await hit.first().waitFor({ timeout: 3000 }).catch(() => {})
      if ((await hit.count()) !== 1) fail(`${theme}: the search does not find the page`)
      const marked = await page.locator('[data-site-search-results] .members-mark').count()
      if (marked !== (levels ? 1 : 0)) fail(`${theme}: ${marked} results marked for members, want ${levels ? 1 : 0}`)
    }
    fs.rmSync(index)
    await ctx.close()
  }

  // The membership pages, working: what each sends the member service.
  if (levels) {
    let state = null
    const ctx = await browser.newContext()
    const posts = await stubMembers(ctx, origin, { state: () => state })
    const page = await ctx.newPage()
    page.setDefaultTimeout(5000)
    page.on('pageerror', (e) => fail(`${theme}: membership: script error: ${e.message}`))
    page.on('dialog', (d) => { fail(`${theme}: membership: a dialog: ${d.message()}`); d.dismiss() })
    const box = page.locator('#membership')
    const posted = (what) => posts.filter((x) => x.what === what).at(-1)
    const want = (cond, msg) => { if (!cond) fail(`${theme}: membership: ${msg}`) }
    // A step that throws is a failure, and the next step still runs.
    const step = (name, fn) => fn().catch((e) => fail(`${theme}: membership: ${name}: ${e.message.split('\n')[0]}`))
    // A membership page, once the script has put what the reader can do
    // in place of the theme's links.
    const open = async (u) => {
      await page.goto(u)
      await page.locator('#membership[data-filled]').waitFor({ timeout: 3000 })
    }

    // Becoming a member: the form, the license, then on to the page.
    await step('becoming a member', async () => {
      await open(`${origin}/signin.html?referrer=${encodeURIComponent('/' + survey)}`)
      await page.fill('#membership-name', 'Ann Example')
      await page.click('#membership .membership-button.primary')
      want(!posted('signup'), 'signed up without accepting the license')
      want(/accept the license/i.test(await box.innerText()), 'no word that the license must be accepted')
      await page.check('#membership-license')
      await page.check('#membership-level-1')
      await Promise.all([page.waitForURL(`${origin}/${survey}`, { timeout: 3000 }).catch(() => {}),
        page.click('#membership .membership-button.primary')])
      const su = posted('signup')
      want(su && su.body.name === 'Ann Example' && su.body.level === 'vip' && su.body.license === LICENSE.version && su.body.mail === false,
        `sign-up sent ${JSON.stringify(su && su.body)}`)
      want(page.url() === `${origin}/${survey}`, `after signing up, at ${page.url()}, not the page asked for`)
    })
    // Signed out: sign in at signet, coming back to finish.
    await step('signing in', async () => {
      state = 'out'
      await open(`${origin}/signin.html?referrer=%2Fmembers%2Fharbour-survey.html`)
      const signIn = await page.locator('#membership a', { hasText: 'Sign in' }).getAttribute('href')
      want(signIn === '/account/login?referrer=' + encodeURIComponent('/signin.html?referrer=%2Fmembers%2Fharbour-survey.html'), `the sign-in link is ${signIn}`)
      const create = await page.locator('#membership a', { hasText: 'Create an account' }).getAttribute('href')
      want(create === '/account/register', `the account link is ${create}`)
      want((await box.locator('a', { hasText: 'Sign in' }).count()) === 1, 'the theme\'s links are still there beside the script\'s')
    })
    // A referrer to another site is never followed.
    await step('referrers', async () => {
      state = 'member'
      for (const bad of ['//evil.test/x', 'https://evil.test/', '/\\evil.test']) {
        await open(`${origin}/signin.html?referrer=${encodeURIComponent(bad)}`)
        const on = await page.locator('#membership a').first().getAttribute('href')
        want(on === '/account.html', `referrer ${bad} gave the link ${on}`)
      }
    })
    // The account page: mail, then leaving.
    await step('the account page', async () => {
      await open(`${origin}/account.html`)
      want((await box.innerText()).includes('Ann Example'), 'the account page does not name the member')
      await page.check('#membership-mail')
      await page.locator('#membership .membership-status', { hasText: 'mailed' }).waitFor({ timeout: 3000 }).catch(() => {})
      want(posted('mail')?.body.on === true, `mail sent ${JSON.stringify(posted('mail')?.body)}`)
      await page.click('#membership button:has-text("Delete my account")')
      want(!posted('delete'), 'deleted without being asked twice')
      await page.click('#membership button:has-text("Yes, delete my account")')
      await box.locator('text=Your account is closed').waitFor({ timeout: 3000 }).catch(() => {})
      want(posted('delete')?.body.confirm === true, 'the delete was not sent with confirm')
    })
    // Mail that bounced: the page says so, and the member can have it
    // sent again.
    await step('mail that bounced', async () => {
      state = 'bounced'
      await open(`${origin}/account.html`)
      const note = page.locator('#membership .membership-mail-stopped')
      want((await note.innerText()).includes('could not be delivered to ann@example.com'), 'the account page does not say the mail bounced')
      const before = posts.filter((x) => x.what === 'mail').length
      await note.locator('button', { hasText: 'Send me mail again' }).click()
      await note.locator('text=Mail will go to ann@example.com again').waitFor({ timeout: 3000 }).catch(() => {})
      const after = posts.filter((x) => x.what === 'mail')
      want(after.length === before + 1 && after.at(-1).body.on === true, `sending mail again sent ${JSON.stringify(after.slice(before))}`)
      want((await note.innerText()).includes('Mail will go to ann@example.com again'), 'the page does not say mail goes again')
      state = 'member'
      await open(`${origin}/account.html`)
      want(!(await page.locator('#membership .membership-mail-stopped').count()), 'an address that works is said to have bounced')
    })
    // The add-ons' sections: drawn from their data, each change sent.
    await step('the add-ons', async () => {
      state = 'member'
      await open(`${origin}/account.html`)
      const sec = page.locator('#membership-addons section')
      await sec.first().locator('input[type=checkbox]').waitFor()
      want((await sec.count()) === 2, `${await sec.count()} add-on sections, want 2 (one is not for this member)`)
      want((await sec.first().locator('h2').innerText()) === 'Comments', 'the section is headed by the add-on\'s title')
      want((await sec.nth(1).innerText()).includes('Shop cannot be reached'), 'an add-on that is down says so')
      await sec.first().locator('input[type=checkbox]').check()
      await sec.first().locator('.membership-status', { hasText: 'Saved' }).waitFor()
      await sec.first().locator('select').selectOption('old')
      await sec.first().locator('input[type=text]').fill('Ann E.')
      await sec.first().locator('button', { hasText: 'Save' }).click()
      await page.waitForTimeout(300)
      const sent = posts.filter((x) => x.what === 'comments').map((x) => JSON.stringify(x.body)).join(' ')
      want(sent === '{"key":"replies","value":true} {"key":"order","value":"old"} {"key":"signature","value":"Ann E."}', `the add-on was sent ${sent}`)
      want((await sec.first().locator('input[type=text]').getAttribute('maxlength')) === '40', 'a text setting keeps its length')
    })
    // The license, changed: accept it.
    await step('the license', async () => {
      state = 'relicense'
      await open(`${origin}/license.html`)
      await page.click('#membership button:has-text("I accept")')
      await box.locator('text=You have accepted').waitFor({ timeout: 3000 }).catch(() => {})
      const li = posted('license')
      want(li && li.body.version === LICENSE.version && li.body.accept === true, `the license answer sent ${JSON.stringify(li && li.body)}`)
    })
    // Signing out, at signet.
    await step('signing out', async () => {
      state = 'member'
      await open(`${origin}/signout.html`)
      await page.click('#membership button:has-text("Sign out")')
      await box.locator('text=You are signed out').waitFor({ timeout: 3000 }).catch(() => {})
      want(posts.some((x) => x.what === 'logout' && x.method === 'POST'), 'signing out did not POST to signet')
    })
    await ctx.close()

    // The service down: the page says so.
    const down = await browser.newContext()
    await stubMembers(down, origin, { down: true })
    const dp = await down.newPage()
    await dp.goto(`${origin}/account.html`)
    await dp.locator('#membership', { hasText: 'not answering' }).waitFor({ timeout: 3000 })
      .catch(() => fail(`${theme}: membership: the service down, and the page does not say`))
    if (!(await dp.locator('#membership a', { hasText: 'Change your password' }).count())) {
      fail(`${theme}: membership: the service down, and the theme's links are gone`)
    }
    await down.close()
  }

  // JavaScript off: the page reads, and nothing that needs a script
  // shows.  The membership pages give the theme's links, which work, and
  // say that the rest needs JavaScript.
  const NOSCRIPT_LINKS = {
    'signin.html': { 'Sign in': '/account/login?referrer=%2fsignin.html', 'Create an account': '/account/register' },
    'signout.html': { 'Sign out': '/account/logout' },
    'account.html': { 'Sign in': '/account/login?referrer=%2fsignin.html', 'Change your password': '/account/account', 'Sign out': '/signout.html' },
    'subscribe.html': { 'Sign in': '/account/login?referrer=%2fsignin.html', 'Become a member': '/signin.html' },
  }
  {
    const ctx = await browser.newContext({ javaScriptEnabled: false, viewport: { width: 360, height: 740 } })
    const page = await ctx.newPage()
    for (const p of ['index.html', survey, ...(levels ? [...Object.keys(NOSCRIPT_LINKS), 'license.html'] : [])]) {
      await page.goto(`${origin}/${p}`)
      const text = await page.evaluate(() => document.body.innerText.length)
      if (text < 100) fail(`${theme} ${p}: almost empty without JavaScript`)
      const member = levels && MEMBER_PAGES.includes(p)
      if (member && !(await page.locator('.membership-noscript').isVisible())) {
        fail(`${theme} ${p}: without JavaScript, nothing says the rest needs it`)
      }
      const links = NOSCRIPT_LINKS[p]
      if (member && links) {
        if (!(await page.locator('#membership').isVisible())) fail(`${theme} ${p}: without JavaScript, the links do not show`)
        const got = Object.fromEntries(await page.locator('#membership a').evaluateAll((as) => as.map((a) => [a.textContent, a.getAttribute('href')])))
        if (JSON.stringify(got) !== JSON.stringify(links)) fail(`${theme} ${p}: without JavaScript, the links are ${JSON.stringify(got)}`)
      }
      for (const sel of ['[data-theme-toggle]', '[data-search]', '[data-toc]', ...(member && links ? [] : ['#membership'])]) {
        if ((await page.locator(sel).count()) && (await page.locator(sel).first().isVisible())) {
          fail(`${theme} ${p}: ${sel} shows without JavaScript`)
        }
      }
    }
    await ctx.close()
  }
  server.close()
}
await browser.close()

if (failures.length) {
  console.log(`themes-check: ${failures.length} failures`)
  process.exit(1)
}
console.log('themes-check: ok')
