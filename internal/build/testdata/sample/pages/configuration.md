---
title: Configuration reference
published: true
date: 2026-10-18T10:00:00Z
updated: 2026-10-18T10:00:00Z
tags:
  - guides
---

Every setting `tide` reads, in the order it reads them.

| Setting | Type | Default | Meaning | Example | Since |
|---------|------|---------|---------|---------|-------|
| `datum` | string | `chart` | The level depths are measured from | `chart`, `mean-low-water` | 1.0 |
| `sections` | list | none | The names of the stretches of quay, in order from south to north | `[slipway, market, breakwater]` | 1.2 |
| `interval` | duration | `5m` | How far apart soundings are taken along a section | `2.5m` | 2.0 |
| `tolerance` | length | `0.1m` | A difference smaller than this is reported as none | `0.05m` | 2.3 |

## Datums

The datum is the zero depths are measured from. A survey and its plan must
use the same one.
