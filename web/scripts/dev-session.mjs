// Runs before `npm run dev`: logs the development user in through the API, signing
// it up the first time, and leaves the session in .env.development.local, where
// the app picks it up (src/api/devSession.ts). The browser then starts logged in.
//
// Development only, and never in the way: if the API isn't running, the app just
// starts logged out. Settings: DEV_LOGIN=off, DEV_USER_EMAIL, DEV_USER_PASSWORD,
// and API_PROXY_TARGET, the API that Vite forwards /v1 to.

import { existsSync, readFileSync, writeFileSync } from 'node:fs'

const FILE = new URL('../.env.development.local', import.meta.url)
const KEY = 'VITE_DEV_SESSION'
const api = process.env.API_PROXY_TARGET ?? 'http://localhost:8080'
const email = process.env.DEV_USER_EMAIL ?? 'dev@example.com'
const password = process.env.DEV_USER_PASSWORD ?? 'dev-password'
// Roma Norte, Mexico City, where the API's demo data is.
const HOME = { label: 'Casa', city: 'Ciudad de México', lat: 19.419, lng: -99.162 }

async function call(method, path, { token, body } = {}) {
  const headers = { Accept: 'application/json' }
  if (token) headers.Authorization = `Bearer ${token}`
  if (body) headers['Content-Type'] = 'application/json'
  const res = await fetch(api + path, {
    method,
    headers,
    body: body && JSON.stringify(body),
    signal: AbortSignal.timeout(5000),
  })
  const data = await res.json().catch(() => null)
  return { status: res.status, data }
}

/** The session from last time, if it still works for this user. */
async function previousSession() {
  const token = readEnv()[KEY]
  if (!token) return null
  const me = await call('GET', '/v1/me', { token })
  return me.status === 200 && me.data.user.email === email ? token : null
}

async function newSession() {
  const login = await call('POST', '/v1/auth/login', { body: { email, password } })
  if (login.status === 200) return login.data.token
  const signup = await call('POST', '/v1/auth/signup', {
    body: { email, password, display_name: 'Dev Owner', role: 'owner' },
  })
  if (signup.status === 201) return signup.data.token
  throw new Error(
    signup.data?.error?.code === 'email_taken'
      ? `${email} exists with another password: set DEV_USER_PASSWORD`
      : `sign-up answered ${signup.status}`,
  )
}

async function ensureHome(token) {
  const locations = await call('GET', '/v1/locations', { token })
  if (locations.status === 200 && locations.data.data.length === 0) {
    await call('POST', '/v1/locations', { token, body: { ...HOME, is_default: true } })
  }
}

function readEnv() {
  if (!existsSync(FILE)) return {}
  return Object.fromEntries(
    readFileSync(FILE, 'utf8')
      .split('\n')
      .filter((line) => line.includes('='))
      .map((line) => [line.slice(0, line.indexOf('=')), line.slice(line.indexOf('=') + 1)]),
  )
}

/** Sets or, with null, removes the session line, keeping the file's other lines. */
function writeSession(token) {
  const lines = existsSync(FILE) ? readFileSync(FILE, 'utf8').split('\n') : []
  const kept = lines.filter((line) => line && !line.startsWith(`${KEY}=`))
  if (token) kept.push(`${KEY}=${token}`)
  if (kept.length || existsSync(FILE)) writeFileSync(FILE, kept.map((l) => `${l}\n`).join(''))
}

try {
  if (process.env.DEV_LOGIN === 'off') {
    writeSession(null)
  } else {
    const token = (await previousSession()) ?? (await newSession())
    await ensureHome(token)
    writeSession(token)
    console.log(`dev login: the app opens logged in as ${email} (password: ${password})`)
  }
} catch (err) {
  writeSession(null)
  const reason = err.name === 'TimeoutError' || err.cause?.code === 'ECONNREFUSED' ? `no API at ${api}` : err.message
  console.warn(`dev login skipped (${reason}): the app starts logged out`)
}
