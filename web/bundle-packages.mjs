// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// A vite plugin that writes bundle-packages.json: the npm packages whose
// code is in the built client, with their versions and licenses.  That
// is what goes into the binary, so it is what the bill of materials
// lists (scripts/sbom.mjs).  The build tools, and what
// the bundler shook out, are not in it.
//
// It is plain JavaScript beside vite.config.ts because it reads files,
// and the client's TypeScript is checked without Node's types.

import { readFileSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import path from 'node:path'

const here = path.dirname(fileURLToPath(import.meta.url))
const NM = '/node_modules/'

export function bundlePackages() {
  return {
    name: 'scribe-bundle-packages',
    apply: 'build',
    generateBundle(_options, bundle) {
      const dirs = new Set()
      for (const out of Object.values(bundle)) {
        if (out.type !== 'chunk') continue
        for (const id of out.moduleIds) {
          const i = id.lastIndexOf(NM)
          if (id.startsWith('\0') || i < 0) continue
          const rest = id.slice(i + NM.length).split('/')
          const name = rest[0].startsWith('@') ? rest.slice(0, 2).join('/') : rest[0]
          dirs.add(id.slice(0, i + NM.length) + name)
        }
      }
      const pkgs = [...dirs].map((dir) => {
        const j = JSON.parse(readFileSync(path.join(dir, 'package.json'), 'utf8'))
        return { name: j.name, version: j.version, license: j.license ?? '', dir: path.relative(here, dir) }
      })
      pkgs.sort((a, b) => (a.name === b.name ? (a.version < b.version ? -1 : 1) : a.name < b.name ? -1 : 1))
      writeFileSync(path.join(here, 'bundle-packages.json'), JSON.stringify(pkgs, null, 2) + '\n')
    },
  }
}
