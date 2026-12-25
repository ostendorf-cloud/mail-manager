// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import type { DayList, Message, MessagePage } from '../../../packages/api-client/src/index'
import { walkGroup } from '../app/utils/bulk'
import {
  accountNames,
  githubRules,
  ruleConditions,
  ruleForm,
  ruleFromMessage,
  ruleInput,
  ruleProblem,
} from '../app/utils/rules'

const message = (values: Partial<Message> = {}): Message => ({
  id: 'm',
  mailbox_id: 'b',
  sender_name: '',
  sender_address: 'a@example.com',
  subject: '',
  received_at: '2026-12-25T08:00:00Z',
  seen: false,
  in_inbox: true,
  state: 'summarized',
  recipients: [],
  ...values,
})

describe('ruleFromMessage', () => {
  it('takes the repository and the kind of a GitHub mail', () => {
    const rule = ruleFromMessage(
      message({
        list_id: 'tool.acme.github.com',
        github_owner: 'acme',
        github_repository: 'tool',
        github_kind: 'release',
      }),
    )
    expect(ruleConditions(rule).map((c) => [c.name, c.value])).toEqual([
      ['github_owner', 'acme'],
      ['github_repository', 'tool'],
      ['github_kind', 'release'],
    ])
    expect(rule).toMatchObject({ mailbox_id: 'b', category: 'automated', place: 'first' })
  })

  it('takes the list, otherwise the sender', () => {
    expect(ruleFromMessage(message({ list_id: 'l.example.com' })).list_id).toBe('l.example.com')
    const rule = ruleFromMessage(message({ category: 'newsletter' }))
    expect(rule).toMatchObject({ sender: 'a@example.com', category: 'newsletter', action: 'keep' })
  })
})

describe('the form', () => {
  it('sends only what is set, and a folder only for a move', () => {
    const form = { ...ruleForm(), sender: '  a@example.com ', target_folder: 'F' }
    expect(ruleInput(form)).toEqual({ sender: 'a@example.com', category: 'info', action: 'keep' })
  })

  it('names what is missing', () => {
    const form = ruleForm()
    expect(ruleProblem(form)).toBe('rules.form.noCondition')
    expect(ruleProblem({ ...form, github_repository: 'r' })).toBe('rules.form.noOwner')
    const move = { ...form, subject: 's', action: 'move' as const }
    expect(ruleProblem(move)).toBe('rules.form.noMailbox')
    expect(ruleProblem({ ...move, mailbox_id: 'b' })).toBe('rules.form.noFolder')
    expect(ruleProblem({ ...move, mailbox_id: 'b', target_folder: 'F' })).toBeNull()
  })
})

describe('the GitHub rules', () => {
  it('reads each account name once', () => {
    expect(accountNames(' acme, Acme  other\n')).toEqual(['Acme', 'other'])
  })

  it('files the own accounts before it keeps releases', () => {
    const rules = githubRules('b', ['acme', 'other'], 'GitHub')
    expect(rules.map((rule) => [rule.github_owner ?? rule.github_kind, rule.action])).toEqual([
      ['acme', 'move'],
      ['other', 'move'],
      ['release', 'keep'],
    ])
    expect(rules.every((rule) => rule.place === 'last' && rule.mailbox_id === 'b')).toBe(true)
  })
})

describe('walkGroup', () => {
  const list = (list_id: string, open_proposals: number): DayList => ({
    list_id,
    count: 1,
    unread: 0,
    in_inbox: 1,
    open_proposals,
  })

  it('walks the group and every list with open proposals', async () => {
    const asked: string[] = []
    const read = async (filter: object): Promise<MessagePage> => {
      const name = Object.values(filter).join()
      asked.push(name)
      return { items: [message({ id: name })] }
    }
    const items = await walkGroup(read, 'automated', 1, [list('a', 2), list('b', 0), list('c', 1)])
    expect(asked).toEqual(['automated', 'a', 'c'])
    expect(items.map((item) => item.id)).toEqual(asked)
  })

  it('leaves out the group when everything is in lists', async () => {
    const read = async (): Promise<MessagePage> => ({ items: [] })
    expect(await walkGroup(read, 'automated', 0, [])).toEqual([])
  })
})

describe('the switch of a notification', () => {
  it('is sent only with keep', () => {
    const form = { ...ruleForm({ category: 'info', action: 'keep', subject: 'Release', notify: true }) }
    expect(ruleInput(form)).toEqual({ subject: 'Release', category: 'info', action: 'keep', notify: true })
    expect(ruleInput({ ...form, action: 'archive' })).not.toHaveProperty('notify')
  })
})
