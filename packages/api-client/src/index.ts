// SPDX-License-Identifier: Elastic-2.0

import createClient, { type Middleware } from 'openapi-fetch'
import type { components, paths } from './schema'

export type { components, paths }
export type Schemas = components['schemas']
export type Problem = Schemas['Problem']
export type ErrorCode = Problem['code']
export type Me = Schemas['Me']
export type Locale = Schemas['Locale']
export type Mailbox = Schemas['Mailbox']
export type MailboxState = Schemas['MailboxState']
export type Security = Schemas['Security']
export type Folder = Schemas['Folder']
export type Day = Schemas['Day']
export type DayCounts = Schemas['DayCounts']
export type DayList = Schemas['DayList']
export type Message = Schemas['Message']
export type MessagePage = Schemas['MessagePage']
export type Group = Schemas['Group']
export type Action = Schemas['Action']
export type ActionKind = Schemas['ActionKind']
export type ActionState = Schemas['ActionState']
export type Result = Schemas['Result']
export type ResultCode = Result['result']
export type Scan = Schemas['Scan']
export type ScanState = Schemas['ScanState']
export type MailboxScan = Schemas['MailboxScan']
export type Sender = Schemas['Sender']
export type SenderPage = Schemas['SenderPage']
export type Unsubscribe = Schemas['Unsubscribe']
export type Cleanup = Schemas['Cleanup']
export type CleanupCreate = Schemas['CleanupCreate']
export type CleanupKind = Schemas['CleanupKind']
export type CleanupState = Schemas['CleanupState']
export type CleanupSample = Schemas['CleanupSample']
export type ReplyProposal = Schemas['ReplyProposal']
export type Draft = Schemas['Draft']
export type Category = Schemas['Category']
export type GitHubKind = Schemas['GitHubKind']
export type Rule = Schemas['Rule']
export type RuleInput = Schemas['RuleInput']
export type RuleCreate = Schemas['RuleCreate']
export type RulePlace = Schemas['RulePlace']
export type RuleAction = Schemas['RuleAction']
export type RulePreview = Schemas['RulePreview']
export type RulePreviewRequest = Schemas['RulePreviewRequest']
export type RuleSuggestion = Schemas['RuleSuggestion']
// Not named PushSubscription, which is the type of the browser.
export type PushBrowser = Schemas['PushSubscription']
export type PushSubscriptionCreate = Schemas['PushSubscriptionCreate']
export type RuleRun = Schemas['RuleRun']
export type DayAutomatic = Schemas['DayAutomatic']

// The values of the enums of the contract. `satisfies` fails the type check when one is wrong.
export const groups = [
  'needs_you',
  'info',
  'newsletter',
  'automated',
  'not_summarized',
] as const satisfies readonly Group[]
export const actionKinds = ['archive', 'move', 'mark_read'] as const satisfies readonly ActionKind[]
export const actionStates = [
  'proposed',
  'confirmed',
  'done',
  'failed',
  'dismissed',
  'obsolete',
] as const satisfies readonly ActionState[]
export const categories = [
  'needs_you',
  'info',
  'newsletter',
  'automated',
] as const satisfies readonly Category[]
export const gitHubKinds = ['issue', 'pull_request', 'release', 'ci'] as const satisfies readonly GitHubKind[]
export const ruleActions = ['keep', 'archive', 'move', 'mark_read'] as const satisfies readonly RuleAction[]
export const rulePlaces = ['first', 'last'] as const satisfies readonly RulePlace[]
export const mailboxStates = ['active', 'sign_in_failed'] as const satisfies readonly MailboxState[]
export const securities = ['tls', 'starttls'] as const satisfies readonly Security[]
export const cleanupKinds = [
  'archive',
  'move',
  'mark_read',
  'delete',
] as const satisfies readonly CleanupKind[]
export const cleanupStates = [
  'preview',
  'running',
  'done',
  'failed',
  'stopped',
] as const satisfies readonly CleanupState[]

/** Error thrown for every answer that is not successful. Carries the status and, when the API sent one, the problem. */
export class ApiError extends Error {
  readonly status: number
  readonly problem: Problem | null

  /** The stable name of the error, or null when the API sent no problem. */
  get code(): ErrorCode | null {
    return this.problem?.code ?? null
  }

  constructor(status: number, message: string, problem: Problem | null) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.problem = problem
  }
}

function isProblem(value: unknown): value is Problem {
  if (typeof value !== 'object' || value === null) return false
  const v = value as Record<string, unknown>
  return typeof v.title === 'string' && typeof v.status === 'number'
}

/** Maps a failed response body to a typed error. A body that is no problem keeps only the status. */
export function toApiError(status: number, body: unknown): ApiError {
  if (isProblem(body)) return new ApiError(status, body.title, body)
  return new ApiError(status, `Request failed with status ${status}`, null)
}

function trimSlashes(value: string): string {
  let end = value.length
  while (end > 0 && value[end - 1] === '/') end -= 1
  return value.slice(0, end)
}

export interface ClientOptions {
  /** Replaces the global `fetch`, for tests. */
  fetch?: typeof fetch
  /** Called for an answer that says the session is missing. */
  onUnauthenticated?: () => void
}

/**
 * Builds the API client. `apiUrl` is the origin of the API from the runtime settings, empty for
 * the origin of the page. The paths of the contract start with `/v1`. Requests carry the session
 * cookie, also when the API has another origin. The client throws an `ApiError` for every answer
 * that is not successful.
 */
export function createApiClient(apiUrl: string, options: ClientOptions = {}) {
  const client = createClient<paths>({
    baseUrl: trimSlashes(apiUrl),
    credentials: 'include',
    ...(options.fetch ? { fetch: options.fetch } : {}),
  })
  const throwOnProblem: Middleware = {
    async onResponse({ response }) {
      if (response.ok) return undefined
      if (response.status === 401) options.onUnauthenticated?.()
      let body: unknown = null
      try {
        body = await response.clone().json()
      } catch {
        body = null
      }
      throw toApiError(response.status, body)
    },
  }
  client.use(throwOnProblem)
  return client
}

export type ApiClient = ReturnType<typeof createApiClient>
