// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { createApiClient, toApiError } from '../../../packages/api-client/src/index'
import { codeMessageKey, errorMessageKey } from '../app/utils/errors'

describe('error texts', () => {
  it('has a text per problem code and a general one for an unknown code', () => {
    expect(codeMessageKey('message_gone')).toBe('errors.code.messageGone')
    expect(codeMessageKey('something_new')).toBe('errors.code.unknown')
    expect(codeMessageKey('toString')).toBe('errors.code.unknown')
    expect(errorMessageKey(toApiError(409, { title: 'Gone', status: 409, code: 'message_gone' }))).toBe(
      'errors.code.messageGone',
    )
    expect(errorMessageKey(toApiError(409, { title: 'No', status: 409, code: 'drafts_unknown' }))).toBe(
      'errors.code.draftsUnknown',
    )
    expect(errorMessageKey(toApiError(502, '<html>'))).toBe('errors.code.server')
    expect(errorMessageKey(new TypeError('offline'))).toBe('errors.network')
  })
})

describe('the client', () => {
  it('sends the session cookie and throws the problem of a failed answer', async () => {
    let seen: Request | undefined
    let signedOut = false
    const client = createApiClient('https://api.example.com/', {
      fetch: (async (request: Request) => {
        seen = request
        return Response.json({ title: 'No', status: 401, code: 'unauthenticated' }, { status: 401 })
      }) as typeof fetch,
      onUnauthenticated: () => (signedOut = true),
    })
    await expect(client.GET('/v1/me')).rejects.toMatchObject({ status: 401, code: 'unauthenticated' })
    expect(seen?.url).toBe('https://api.example.com/v1/me')
    expect(seen?.credentials).toBe('include')
    expect(signedOut).toBe(true)
  })
})
