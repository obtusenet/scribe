// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// What the message bar says after an operation.
//
// An operation that was done can still come back with a warning: the
// site could not be rebuilt, or a post-* hook failed.  The operation
// stands, and the user is told.  A pre-* hook that
// refuses answers 422 with what the hook said.

import { ApiError } from './api'

export type Tone = 'ok' | 'error'

/** done, with the warning in brackets if there is one. */
export function outcome(done: string, warning?: string): [string, Tone] {
  return warning ? [`${done} (${warning})`, 'error'] : [done, 'ok']
}

/** The message for an operation that failed.  A refusal by a pre-*
 * hook says that the operation did not happen, then why. */
export function refusal(err: unknown, notDone: string): string {
  if (err instanceof ApiError && err.status === 422) return `${notDone}: ${err.message}`
  if (err instanceof Error) return err.message
  return String(err)
}
