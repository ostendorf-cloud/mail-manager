// SPDX-License-Identifier: Elastic-2.0

import type { GitHubKind, Message, Rule, RuleCreate, RuleInput } from '@mail-manager/api-client'
import { messageKey } from './message-key'

/** The conditions of a rule, in the order they are shown. */
export const conditionNames = [
  'sender',
  'recipient',
  'subject',
  'list_id',
  'github_owner',
  'github_repository',
  'github_reason',
  'github_kind',
] as const

export type ConditionName = (typeof conditionNames)[number]

// The keys are declared with messageKey, so that the i18n check can see them.
export const conditionKeys: Record<ConditionName, string> = {
  sender: messageKey('rules.condition.sender'),
  recipient: messageKey('rules.condition.recipient'),
  subject: messageKey('rules.condition.subject'),
  list_id: messageKey('rules.condition.list'),
  github_owner: messageKey('rules.condition.owner'),
  github_repository: messageKey('rules.condition.repository'),
  github_reason: messageKey('rules.condition.reason'),
  github_kind: messageKey('rules.condition.kind'),
}

/** One condition in words: what is compared, and with what. */
export interface Condition {
  name: ConditionName
  labelKey: string
  value: string
}

/** The conditions of a rule, to put it into words. */
export function ruleConditions(rule: RuleInput): Condition[] {
  return conditionNames.flatMap((name) => {
    const value = rule[name]
    return value ? [{ name, labelKey: conditionKeys[name], value }] : []
  })
}

/** What a form holds. An empty string is a condition that is not set. */
export interface RuleForm extends Record<ConditionName, string> {
  mailbox_id: string
  category: RuleInput['category']
  action: RuleInput['action']
  target_folder: string
  notify: boolean
}

export function ruleForm(rule?: RuleInput): RuleForm {
  return {
    mailbox_id: rule?.mailbox_id ?? '',
    sender: rule?.sender ?? '',
    recipient: rule?.recipient ?? '',
    subject: rule?.subject ?? '',
    list_id: rule?.list_id ?? '',
    github_owner: rule?.github_owner ?? '',
    github_repository: rule?.github_repository ?? '',
    github_reason: rule?.github_reason ?? '',
    github_kind: rule?.github_kind ?? '',
    category: rule?.category ?? 'info',
    action: rule?.action ?? 'keep',
    target_folder: rule?.target_folder ?? '',
    notify: rule?.notify ?? false,
  }
}

/** The body of a request: only what is set, a folder only for a move and a notification only for keep. */
export function ruleInput(form: RuleForm): RuleInput {
  const input: RuleInput = { category: form.category, action: form.action }
  if (form.mailbox_id) input.mailbox_id = form.mailbox_id
  for (const name of conditionNames) {
    const value = form[name].trim()
    if (!value) continue
    if (name === 'github_kind') input.github_kind = value as GitHubKind
    else input[name] = value
  }
  if (form.action === 'move' && form.target_folder) input.target_folder = form.target_folder
  if (form.action === 'keep' && form.notify) input.notify = true
  return input
}

/** What keeps a form from being a rule, as a message key, or nothing. */
export function ruleProblem(form: RuleForm): string | null {
  const input = ruleInput(form)
  if (ruleConditions(input).length === 0) return messageKey('rules.form.noCondition')
  if (input.github_repository && !input.github_owner) return messageKey('rules.form.noOwner')
  if (form.action === 'move' && !input.mailbox_id) return messageKey('rules.form.noMailbox')
  if (form.action === 'move' && !input.target_folder) return messageKey('rules.form.noFolder')
  return null
}

/**
 * A rule for mails like this one: of GitHub the repository and the kind, of another list the list,
 * otherwise the sender. It goes to the top, so that it wins over the others.
 */
export function ruleFromMessage(message: Message): RuleCreate {
  const conditions: Partial<RuleInput> =
    message.github_owner && message.github_repository
      ? {
          github_owner: message.github_owner,
          github_repository: message.github_repository,
          ...(message.github_kind ? { github_kind: message.github_kind } : {}),
        }
      : message.list_id
        ? { list_id: message.list_id }
        : { sender: message.sender_address }
  return {
    ...conditions,
    mailbox_id: message.mailbox_id,
    category: message.category ?? (message.list_id ? 'automated' : 'info'),
    action: 'keep',
    place: 'first',
  }
}

export const maxAccounts = 10

/** The names of accounts a person typed, separated by commas or spaces, each once. */
export function accountNames(text: string): string[] {
  const names = text.split(/[\s,]+/).filter(Boolean)
  return [...new Map(names.map((name) => [name.toLowerCase(), name])).values()]
}

/**
 * The rules that sort GitHub mail: everything of the own accounts goes to the folder, and releases
 * of others stay in the inbox. They are added at the end of the list, in this order.
 */
export function githubRules(mailboxId: string, names: string[], folder: string): RuleCreate[] {
  return [
    ...names.map((name): RuleCreate => ({
      mailbox_id: mailboxId,
      github_owner: name,
      category: 'automated',
      action: 'move',
      target_folder: folder,
      place: 'last',
    })),
    {
      mailbox_id: mailboxId,
      sender: 'notifications@github.com',
      github_kind: 'release',
      category: 'info',
      action: 'keep',
      place: 'last',
    },
  ]
}

/** A stored rule without what only the server says about it. */
export function ruleBody({ id: _id, ...rule }: Rule): RuleInput {
  return rule
}
