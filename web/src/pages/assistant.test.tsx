import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, onTestFinished, vi } from 'vitest'
import { session } from '../api/session'
import type { AssistantTurn } from '../api/types'
import { mockApi, renderApp, sampleUser } from '../test/utils'

const me = { 'GET /v1/me': () => ({ status: 200, body: { user: sampleUser } }) }
const reply = (turn: AssistantTurn | { error: { code: string; message: string } }, status = 200) => () => ({
  status,
  body: turn,
})

const question: AssistantTurn = {
  thread_id: 't1',
  status: 'question',
  question: 'What condition is “Dog bed” in: new, like new, good or fair?',
}
const approval: AssistantTurn = {
  thread_id: 't1',
  status: 'approval',
  proposals: [
    {
      item: { category: 'beds', title: 'Dog bed', species: 'dog', size: 'm', condition: 'good', quantity: 2 },
      description: 'A washable bed.',
      offer: { need_title: 'Dog beds', association_name: 'Sample Refuge', distance_m: 2992, quantity: 2 },
    },
    {
      item: { category: 'toys', title: 'Ball', species: null, size: null, condition: 'new', quantity: 1 },
      description: 'A new ball.',
      offer: null,
    },
  ],
}
const done = (approved: boolean): AssistantTurn => ({
  thread_id: 't1',
  status: 'done',
  found_items: true,
  approved,
  skipped: [],
  results: approved
    ? [
        { title: 'Dog bed', listed: true, offered_to: 'Sample Refuge', error: null },
        { title: 'Ball', listed: true, offered_to: null, error: null },
      ]
    : [],
})

function bodies(fetchMock: ReturnType<typeof mockApi>) {
  return fetchMock.mock.calls
    .filter(([url]) => String(url).startsWith('/agent'))
    .map(([url, init]) => [String(url), JSON.parse(String(init?.body))])
}

async function say(text: string) {
  await userEvent.type(await screen.findByRole('textbox'), text)
  await userEvent.click(screen.getByRole('button', { name: 'Send' }))
}

beforeEach(() => session.setToken('bcs_stored'))

describe('assistant', () => {
  it('asks, shows the plan, and acts only after yes', async () => {
    const fetchMock = mockApi({
      ...me,
      'POST /agent/threads': reply(question),
      'POST /agent/threads/t1/reply': ({ body }) => ({
        status: 200,
        body: JSON.parse(String(body)).reply === true ? done(true) : approval,
      }),
    })
    renderApp('/assistant')

    await say('a dog bed and a ball')
    expect(await screen.findByText(/What condition is “Dog bed” in/)).toBeInTheDocument()
    expect(screen.getByText('a dog bed and a ball')).toBeInTheDocument()

    await say('good')
    expect(await screen.findByText(/Offer 2 to Sample Refuge, 3.0 km away: “Dog beds”/)).toBeInTheDocument()
    expect(screen.getByText(/only list it/)).toBeInTheDocument()
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'List and offer' }))
    expect(await screen.findByText(/listed and offered to Sample Refuge/)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'See my items' })).toHaveAttribute('href', '/items')

    expect(bodies(fetchMock)).toEqual([
      ['/agent/threads', { message: 'a dog bed and a ball' }],
      ['/agent/threads/t1/reply', { reply: 'good' }],
      ['/agent/threads/t1/reply', { reply: true }],
    ])
    // A new message starts a new conversation.
    expect(screen.getByRole('textbox')).toBeEnabled()
  })

  it('lists nothing when the owner says no', async () => {
    const fetchMock = mockApi({
      ...me,
      'POST /agent/threads': reply(approval),
      'POST /agent/threads/t1/reply': reply(done(false)),
    })
    renderApp('/assistant')

    await say('a dog bed')
    await userEvent.click(await screen.findByRole('button', { name: 'Not now' }))
    expect(await screen.findByText('OK, I listed nothing.')).toBeInTheDocument()
    expect(bodies(fetchMock).at(-1)).toEqual(['/agent/threads/t1/reply', { reply: false }])
  })

  it('fills in the example on Tab, only into an empty first message', async () => {
    mockApi(me)
    renderApp('/assistant')
    const box = await screen.findByRole('textbox')
    expect(box).toHaveAttribute('placeholder', expect.stringContaining('press Tab'))
    await userEvent.click(box)
    await userEvent.tab()
    expect(box).toHaveValue('A medium dog bed in good condition and two leashes')
    expect(box).toHaveFocus()

    await userEvent.clear(box)
    await userEvent.type(box, 'a ball')
    await userEvent.tab()
    expect(box).toHaveValue('a ball')
    expect(box).not.toHaveFocus()
  })

  it('says when there is nothing to give away', async () => {
    mockApi({ ...me, 'POST /agent/threads': reply({ ...(done(false) as Extract<AssistantTurn, { status: 'done' }>), found_items: false }) })
    renderApp('/assistant')
    await say('hello')
    expect(await screen.findByText(/couldn't find anything to give away/)).toBeInTheDocument()
  })

  it('says when the assistant is not running', async () => {
    mockApi({ ...me, 'POST /agent/threads': () => ({ status: 502 }) })
    renderApp('/assistant')
    await say('a dog bed')
    expect(await screen.findByRole('alert')).toHaveTextContent("The assistant isn't available right now.")
  })

  it('offers to start over after a failed step', async () => {
    mockApi({
      ...me,
      'POST /agent/threads': reply(approval),
      'POST /agent/threads/t1/reply': reply({ error: { code: 'model_unavailable', message: 'The assistant’s model is not available.' } }, 502),
    })
    renderApp('/assistant')

    await say('a dog bed')
    await userEvent.click(await screen.findByRole('button', { name: 'List and offer' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('model is not available')
    expect(screen.queryByRole('button', { name: 'List and offer' })).not.toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Start over' }))
    expect(screen.getByRole('textbox')).toBeEnabled()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it('can be left when scrolling returns a value', async () => {
    // Some browsers' scrollIntoView returns a Promise. An effect that returns it
    // makes React call it as a cleanup function when the page goes away.
    Element.prototype.scrollIntoView = vi.fn(() => Promise.resolve()) as unknown as Element['scrollIntoView']
    onTestFinished(() => {
      delete (Element.prototype as Partial<Element>).scrollIntoView
    })
    mockApi({
      ...me,
      'GET /v1/items': () => ({ status: 200, body: { data: [] } }),
      'GET /v1/matches': () => ({ status: 200, body: { data: [] } }),
    })
    renderApp('/assistant')

    await screen.findByRole('heading', { name: 'Donation assistant' })
    await userEvent.click(screen.getByRole('link', { name: 'My items' }))
    expect(await screen.findByRole('heading', { name: 'My items' })).toBeInTheDocument()
  })

  it('is in the menu for owners', async () => {
    mockApi(me)
    renderApp('/')
    await userEvent.click(await screen.findByRole('link', { name: 'Assistant' }))
    expect(await screen.findByRole('heading', { name: 'Donation assistant' })).toBeInTheDocument()
  })
})
