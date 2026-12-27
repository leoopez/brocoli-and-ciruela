import { useMutation, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useEffect, useRef, useState } from 'react'
import { Link } from 'react-router'
import { ApiError } from '../api/client'
import { assistantApi } from '../api/endpoints'
import type { AssistantProposal, AssistantTurn } from '../api/types'
import { formatDistance } from '../lib/format'
import { conditionLabels, sizeLabels, speciesLabels } from '../lib/labels'

type Entry =
  | { id: number; from: 'owner'; text: string }
  | { id: number; from: 'assistant'; turn: AssistantTurn; after?: AssistantTurn }
  | { id: number; from: 'assistant'; error: unknown }

// Omit on each member of the union, so each keeps its own fields.
type NewEntry = Entry extends infer E ? (E extends Entry ? Omit<E, 'id'> : never) : never

type Send = { reply: string | boolean; shown: string }

const EXAMPLE = 'A medium dog bed in good condition and two leashes'

export function AssistantPage() {
  const queryClient = useQueryClient()
  const [entries, setEntries] = useState<Entry[]>([])
  const [text, setText] = useState('')
  const nextId = useRef(0)
  const endRef = useRef<HTMLDivElement>(null)

  // The conversation is waiting on its latest turn, unless that turn finished it.
  const latest = [...entries].reverse().find((e) => e.from === 'assistant' && 'turn' in e)
  const current = latest && 'turn' in latest && latest.turn.status !== 'done' ? latest.turn : null
  const last = entries.at(-1)
  // A failed step leaves the conversation half done: the only way on is to start over.
  const stuck = last !== undefined && 'error' in last && current !== null

  const add = (entry: NewEntry) => setEntries((all) => [...all, { ...entry, id: nextId.current++ } as Entry])

  const send = useMutation({
    mutationFn: ({ reply }: Send) =>
      current ? assistantApi.reply(current.thread_id, reply) : assistantApi.start(String(reply)),
    onMutate: ({ shown }) => add({ from: 'owner', text: shown }),
    onSuccess: (turn) => {
      add({ from: 'assistant', turn, after: current ?? undefined })
      if (turn.status === 'done' && turn.results.some((r) => r.listed)) {
        void queryClient.invalidateQueries({ queryKey: ['items'] })
        void queryClient.invalidateQueries({ queryKey: ['matches'] })
      }
    },
    onError: (error) => add({ from: 'assistant', error }),
  })

  // Braces matter: an effect may only return a cleanup function, and some browsers'
  // scrollIntoView returns a Promise.
  useEffect(() => {
    endRef.current?.scrollIntoView?.({ block: 'nearest' })
  }, [entries, send.isPending])

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const message = text.trim()
    if (!message) return
    setText('')
    send.mutate({ reply: message, shown: message })
  }

  function startOver() {
    setEntries([])
    setText('')
  }

  const asking = current?.status === 'question'
  const approving = current?.status === 'approval'

  return (
    <section className="card chat">
      <div className="card-header">
        <h1>Donation assistant</h1>
        {entries.length > 0 && (
          <button type="button" className="button button-secondary button-small" onClick={startOver} disabled={send.isPending}>
            Start over
          </button>
        )}
      </div>

      <div className="chat-log" role="log" aria-live="polite" aria-label="Conversation">
        <p className="bubble bubble-assistant">
          Tell me what you'd like to give away, in your own words. I'll find associations near you that need it, and I won't
          list or offer anything until you say yes.
        </p>
        {entries.map((entry) => (
          <ChatEntry key={entry.id} entry={entry} />
        ))}
        {send.isPending && (
          <p className="bubble bubble-assistant muted" role="status">
            Thinking…
          </p>
        )}
        <div ref={endRef} />
      </div>

      {stuck ? null : approving && !send.isPending ? (
        <div className="actions">
          <button type="button" className="button" onClick={() => send.mutate({ reply: true, shown: 'Yes, go ahead.' })}>
            List and offer
          </button>
          <button
            type="button"
            className="button button-secondary"
            onClick={() => send.mutate({ reply: false, shown: 'No, not now.' })}
          >
            Not now
          </button>
        </div>
      ) : (
        !approving && (
          <form onSubmit={onSubmit} className="chat-input">
            <label className="visually-hidden" htmlFor="chat-message">
              {asking ? 'Your answer' : 'What would you like to give away?'}
            </label>
            <textarea
              id="chat-message"
              rows={2}
              maxLength={2000}
              value={text}
              onChange={(e) => setText(e.target.value)}
              onKeyDown={(e) => {
                // Tab fills in the example, but only into an empty first message, so
                // otherwise it still moves focus as usual.
                if (e.key === 'Tab' && !e.shiftKey && !asking && !text) {
                  e.preventDefault()
                  setText(EXAMPLE)
                  return
                }
                if (e.key === 'Enter' && !e.shiftKey) {
                  e.preventDefault()
                  e.currentTarget.form?.requestSubmit()
                }
              }}
              placeholder={asking ? 'Your answer' : `${EXAMPLE} (press Tab to use this example)`}
              disabled={send.isPending}
            />
            <button type="submit" className="button" disabled={send.isPending || !text.trim()}>
              Send
            </button>
          </form>
        )
      )}
    </section>
  )
}

function ChatEntry({ entry }: { entry: Entry }) {
  if (entry.from === 'owner') return <p className="bubble bubble-owner">{entry.text}</p>
  if ('error' in entry) return <ErrorBubble error={entry.error} />
  const { turn, after } = entry
  if (turn.status === 'question') return <p className="bubble bubble-assistant pre-line">{turn.question}</p>
  if (turn.status === 'approval') return <Plan proposals={turn.proposals} />
  return <Outcome turn={turn} declined={after?.status === 'approval' && !turn.approved} />
}

function Plan({ proposals }: { proposals: AssistantProposal[] }) {
  return (
    <div className="bubble bubble-assistant">
      <p>Here's what I'd do. Nothing happens until you say yes.</p>
      <ul className="plan">
        {proposals.map((p, i) => {
          const facts = [
            p.item.species && speciesLabels[p.item.species],
            p.item.size && sizeLabels[p.item.size],
            p.item.condition && conditionLabels[p.item.condition],
          ].filter(Boolean)
          return (
            <li key={i}>
              <strong>
                {p.item.quantity} × {p.item.title}
              </strong>
              {facts.length > 0 && <span className="muted"> · {facts.join(' · ')}</span>}
              <div>{p.description}</div>
              <div className="muted">
                {p.offer
                  ? `Offer ${p.offer.quantity} to ${p.offer.association_name}, ${formatDistance(p.offer.distance_m)} away: “${p.offer.need_title}”`
                  : 'No association nearby is asking for this, so I would only list it.'}
              </div>
            </li>
          )
        })}
      </ul>
    </div>
  )
}

function Outcome({ turn, declined }: { turn: Extract<AssistantTurn, { status: 'done' }>; declined: boolean }) {
  if (!turn.found_items) {
    return (
      <p className="bubble bubble-assistant">
        I couldn't find anything to give away in that. Tell me what you have, for example “a medium dog bed in good
        condition”.
      </p>
    )
  }
  const skipped = turn.skipped.map((title) => (
    <li key={title}>I left out “{title}”: I need to know its condition to list it.</li>
  ))
  if (!turn.approved) {
    return (
      <div className="bubble bubble-assistant">
        <p>{declined ? 'OK, I listed nothing.' : "I couldn't list anything."}</p>
        {skipped.length > 0 && <ul className="plan">{skipped}</ul>}
      </div>
    )
  }
  return (
    <div className="bubble bubble-assistant">
      <ul className="plan">
        {turn.results.map((r, i) => (
          <li key={i}>
            <strong>{r.title}</strong>:{' '}
            {r.offered_to
              ? `listed and offered to ${r.offered_to}.`
              : r.listed
                ? 'listed.'
                : "I couldn't list it."}
            {r.error && <span className="muted"> ({r.error})</span>}
          </li>
        ))}
        {skipped}
      </ul>
      {turn.results.some((r) => r.listed) && (
        <p>
          <Link to="/items">See my items</Link>
        </p>
      )}
    </div>
  )
}

function ErrorBubble({ error }: { error: unknown }) {
  let message = 'Something went wrong. Please try again.'
  let extra = null
  if (error instanceof ApiError) {
    if (error.code === 'http_error' || error.code === 'network_error') {
      message = "The assistant isn't available right now."
      if (import.meta.env.DEV) extra = ' Is `make agent-serve` running?'
    } else {
      message = error.message
    }
    if (error.code === 'no_location') {
      extra = (
        <>
          {' '}
          <Link to="/items/new">Add one</Link>
        </>
      )
    }
  }
  return (
    <p className="bubble bubble-assistant form-error" role="alert">
      {capitalize(message)}
      {extra} Use “Start over” to try again.
    </p>
  )
}

const capitalize = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)
