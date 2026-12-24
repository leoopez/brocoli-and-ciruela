// Runs before `npm run dev`: logs the development user in through the API, signing
// it up the first time, and leaves the session in .env.development.local, where
// the app picks it up (src/api/devSession.ts). The browser then starts logged in.
// The first time, it also gives the user a home address and lists mock items.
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

// Listed for the development user while it has none. Most fit a need of a demo
// refuge nearby (internal/demo/areas.go), so "Offer to a refuge" has something to
// show; the fish tank fits none.
const ITEMS = [
  { category: 'beds', title: 'Cama para perro grande', species: 'dog', size: 'l', condition: 'good',
    description: 'Funda lavable, mi perro ya no la usa.' },
  { category: 'litter', title: 'Arenero con tapa', species: 'cat', condition: 'like_new' },
  { category: 'carriers', title: 'Transportadora para gato', species: 'cat', size: 'm', condition: 'good' },
  { category: 'leashes', title: 'Correa de nylon', species: 'dog', condition: 'fair', quantity: 2 },
  { category: 'bowls', title: 'Platos de acero inoxidable', species: 'any', condition: 'new', quantity: 4 },
  { category: 'clothing', title: 'Suéter para perro pequeño', species: 'dog', size: 'xs', condition: 'like_new' },
  { category: 'toys', title: 'Rascador para gato', species: 'cat', condition: 'good',
    description: 'Tiene algo de uso, pero está firme.' },
  { category: 'other', title: 'Pecera de 40 litros', species: 'fish', condition: 'good' },
]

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

/** Lists the mock items, if the user has none. Returns how many were listed. */
async function ensureItems(token) {
  const items = await call('GET', '/v1/items?limit=1', { token })
  if (items.status !== 200 || items.data.data.length > 0) return 0
  let listed = 0
  for (const item of ITEMS) {
    const res = await call('POST', '/v1/items', { token, body: item })
    if (res.status === 201) listed++
    else console.warn(`dev login: couldn't list "${item.title}" (${res.data?.error?.code ?? res.status})`)
  }
  return listed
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
    const listed = await ensureItems(token)
    writeSession(token)
    console.log(`dev login: the app opens logged in as ${email} (password: ${password})`)
    if (listed) console.log(`dev login: listed ${listed} mock items for ${email}`)
  }
} catch (err) {
  writeSession(null)
  const reason = err.name === 'TimeoutError' || err.cause?.code === 'ECONNREFUSED' ? `no API at ${api}` : err.message
  console.warn(`dev login skipped (${reason}): the app starts logged out`)
}
