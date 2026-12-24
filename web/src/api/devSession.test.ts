import { beforeEach, describe, expect, it } from 'vitest'
import { applyDevSession } from './devSession'
import { session } from './session'

beforeEach(() => localStorage.clear())

describe('applyDevSession', () => {
  it('logs the browser in with the dev session', () => {
    applyDevSession('bcs_dev1')
    expect(session.getToken()).toBe('bcs_dev1')
  })

  it('does nothing without a dev session', () => {
    applyDevSession(undefined)
    expect(session.getToken()).toBeNull()
  })

  it('keeps whoever is already logged in', () => {
    session.setToken('bcs_someone')
    applyDevSession('bcs_dev1')
    expect(session.getToken()).toBe('bcs_someone')
  })

  it('lets a logout stick until there is a new dev session', () => {
    applyDevSession('bcs_dev1')
    session.clear() // logged out
    applyDevSession('bcs_dev1') // a reload
    expect(session.getToken()).toBeNull()

    applyDevSession('bcs_dev2') // the dev server restarted with a new session
    expect(session.getToken()).toBe('bcs_dev2')
  })
})
