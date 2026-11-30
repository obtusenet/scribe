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
//   - with JavaScript off, the page is empty or the toggle shows.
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

function serve(root) {
  const server = http.createServer((req, res) => {
    let p = decodeURIComponent(new URL(req.url, 'http://x').pathname)
    if (p.endsWith('/')) p += 'index.html'
    const file = path.join(root, path.normalize(p))
    if (!file.startsWith(root) || !fs.existsSync(file) || fs.statSync(file).isDirectory()) {
      res.writeHead(404).end('not found')
      return
    }
    res.writeHead(200, { 'Content-Type': TYPES[path.extname(file)] ?? 'application/octet-stream' })
    res.end(req.method === 'HEAD' ? undefined : fs.readFileSync(file))
  })
  return new Promise((resolve) => server.listen(0, '127.0.0.1', () => resolve(server)))
}

const WIDTHS = [[360, 740], [768, 1024], [1280, 900]]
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
  // survey is a page for basic members, in basic/ and not at the root.
  const base = theme.replace(/-levels$/, '')
  const levels = base !== theme
  const survey = levels ? 'basic/harbour-survey.html' : 'harbour-survey.html'
  const pages = ['index.html', ...fs.readdirSync(root).filter((f) => f.endsWith('.html') && f !== 'index.html').sort()]
  const tagDir = path.join(root, 'tags')
  if (fs.existsSync(tagDir)) pages.push('tags/' + fs.readdirSync(tagDir).sort()[0])
  if (levels) {
    pages.push('basic/index.html', survey)
    const levelTags = path.join(root, 'basic', 'tags')
    if (fs.existsSync(levelTags)) pages.push('basic/tags/' + fs.readdirSync(levelTags).sort()[0])
  }
  console.log(`${theme}: ${pages.length} pages`)

  for (const scheme of ['light', 'dark']) {
    for (const [width, height] of WIDTHS) {
      const ctx = await browser.newContext({ viewport: { width, height }, colorScheme: scheme })
      const page = await ctx.newPage()
      page.on('request', (r) => {
        if (!r.url().startsWith(origin) && !r.url().startsWith('data:')) fail(`${theme}: a request to ${r.url()}`)
      })
      page.on('pageerror', (e) => fail(`${theme}: script error: ${e.message}`))
      for (const p of pages) {
        await page.goto(`${origin}/${p}`)
        const where = `${theme} ${p} ${width}px ${scheme}`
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
    // With levels, the index is the level's, in its directory, and the
    // box loads that one: there is none at the root to fall back on.
    const tree = levels ? 'basic/' : ''
    const index = path.join(root, tree, 'search-index.json')
    fs.writeFileSync(index, JSON.stringify([
      { url: `/${survey}`, title: 'What the harbour survey found', text: 'soundings along the east quay' },
      { url: '/about.html', title: 'About these notes', text: 'field notes' },
    ]))
    await page.goto(`${origin}/${tree}index.html`)
    const box = page.locator('[data-search]')
    await box.waitFor({ state: 'visible', timeout: 3000 }).catch(() => fail(`${theme}: the search box does not show with an index`))
    if (await box.isVisible()) {
      await page.fill('[data-site-search]', 'quay')
      const hit = page.locator('[data-site-search-results] a')
      await hit.first().waitFor({ timeout: 3000 }).catch(() => {})
      if ((await hit.count()) !== 1) fail(`${theme}: the search does not find the page`)
    }
    fs.rmSync(index)
    await ctx.close()
  }

  // JavaScript off: the page reads, and nothing that needs a script shows.
  {
    const ctx = await browser.newContext({ javaScriptEnabled: false, viewport: { width: 360, height: 740 } })
    const page = await ctx.newPage()
    for (const p of ['index.html', survey]) {
      await page.goto(`${origin}/${p}`)
      const text = await page.evaluate(() => document.body.innerText.length)
      if (text < 100) fail(`${theme} ${p}: almost empty without JavaScript`)
      for (const sel of ['[data-theme-toggle]', '[data-search]', '[data-toc]']) {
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
