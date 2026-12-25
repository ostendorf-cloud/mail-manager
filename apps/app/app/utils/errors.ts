// SPDX-License-Identifier: Elastic-2.0

import { ApiError, type ErrorCode, type ResultCode } from '@mail-manager/api-client'
import type { Taken } from './bulk'
import { messageKey } from './message-key'

// The keys are declared with messageKey, so that the i18n check can see them.
const byCode: Record<ErrorCode, string> = {
  invalid_request: messageKey('errors.code.invalidRequest'),
  unauthenticated: messageKey('errors.code.unauthenticated'),
  forbidden: messageKey('errors.code.forbidden'),
  not_found: messageKey('errors.code.notFound'),
  method_not_allowed: messageKey('errors.code.server'),
  too_large: messageKey('errors.code.tooLarge'),
  rate_limited: messageKey('errors.code.rateLimited'),
  internal: messageKey('errors.code.server'),
  unavailable: messageKey('errors.code.unavailable'),
  mailbox_limit: messageKey('errors.code.mailboxLimit'),
  mailbox_exists: messageKey('errors.code.mailboxExists'),
  host_not_allowed: messageKey('errors.code.hostNotAllowed'),
  connect_failed: messageKey('errors.code.connectFailed'),
  tls_failed: messageKey('errors.code.tlsFailed'),
  sign_in_failed: messageKey('errors.code.signInFailed'),
  inbox_unavailable: messageKey('errors.code.inboxUnavailable'),
  mailbox_unavailable: messageKey('errors.code.mailboxUnavailable'),
  message_gone: messageKey('errors.code.messageGone'),
  move_not_supported: messageKey('errors.code.moveNotSupported'),
  archive_unknown: messageKey('errors.code.archiveUnknown'),
  action_open: messageKey('errors.code.actionOpen'),
  trash_unknown: messageKey('errors.code.trashUnknown'),
  scan_needed: messageKey('errors.code.scanNeeded'),
  recipient_unknown: messageKey('errors.code.recipientUnknown'),
  sender_unknown: messageKey('errors.code.senderUnknown'),
  drafts_unknown: messageKey('errors.code.draftsUnknown'),
  draft_unconfirmed: messageKey('errors.code.draftUnconfirmed'),
  model_unavailable: messageKey('errors.code.modelUnavailable'),
  model_unusable: messageKey('errors.code.modelUnusable'),
  rule_limit: messageKey('errors.code.ruleLimit'),
  push_off: messageKey('errors.code.pushOff'),
  push_subscription_limit: messageKey('errors.code.pushSubscriptionLimit'),
  folder_not_allowed: messageKey('errors.code.folderNotAllowed'),
  run_open: messageKey('errors.code.runOpen'),
}

/** Codes that only a run or an undo stores. */
const stored: Record<string, string> = {
  run_outdated: messageKey('errors.code.runOutdated'),
  folder_unavailable: messageKey('errors.code.folderUnavailable'),
}

/**
 * The message key of the `error_code` of an action or a mailbox. These fields are plain strings, so
 * a code without a text of its own gets the general one.
 */
export function codeMessageKey(code: string): string {
  if (Object.hasOwn(stored, code)) return stored[code]!
  return Object.hasOwn(byCode, code) ? byCode[code as ErrorCode] : messageKey('errors.code.unknown')
}

/** The message key of a failed request: one text per error code, one for an unreachable API. */
export function errorMessageKey(error: unknown): string {
  if (error instanceof ApiError) {
    return (error.code && byCode[error.code]) || messageKey('errors.code.server')
  }
  return messageKey('errors.network')
}

/** Why an undo failed. A mail that is gone is not in the folder the rule moved it to. */
export function undoMessageKey(code: string): string {
  return code === 'message_gone' ? messageKey('undo.gone') : codeMessageKey(code)
}

/** Why the server did not take one id of a call for several. */
export const resultMessageKeys: Record<Exclude<ResultCode, Taken>, string> = {
  not_found: messageKey('bulk.refused.notFound'),
  not_open: messageKey('bulk.refused.notOpen'),
  move_not_supported: messageKey('bulk.refused.moveNotSupported'),
  archive_unknown: messageKey('bulk.refused.archiveUnknown'),
  action_open: messageKey('bulk.refused.actionOpen'),
}
