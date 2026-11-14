---
title: Getting started
published: true
date: 2026-10-20T10:00:00Z
updated: 2026-10-20T10:00:00Z
description: Install the tools, check out the readings, and run your first plot.
tags:
  - guides
---

This guide takes about ten minutes. You need a terminal and an hour of
readings to work with.

## Install

Copy the `tide` program somewhere on your `PATH`, and check that it runs:

```
$ tide version
tide 2.4.0
```

## Read a file

`tide read` takes a file of soundings and prints a summary of each section.

### Options

- `-from` and `-to` limit the readings to a range of dates.
- `-section` picks one section of the quay.

## Plot it

`tide plot` writes an SVG next to the file it reads.
