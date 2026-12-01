import { useEffect, useRef, useState } from 'react'

import type { ChatMessage } from '../lib/chat'
import { buildCitationIndex, linkCitations } from '../lib/citations'
import { plural } from '../lib/format'
import { MarkdownText } from './markdown'
import { SourcesPanel } from './sources-panel'

interface ChatMessageViewProps {
  message: ChatMessage
  streaming: boolean
  onActivateSource: (n: number) => void
}

export function ChatMessageView({ message, streaming, onActivateSource }: ChatMessageViewProps) {
  if (message.role === 'user') {
    return <UserMessage message={message} />
  }
  return (
    <AssistantMessage message={message} streaming={streaming} onActivateSource={onActivateSource} />
  )
}

function UserMessage({ message }: { message: ChatMessage }) {
  return (
    <article className="flex justify-end">
      <div className="max-w-[460px] rounded-[10px] rounded-br-[4px] border border-accent/20 bg-accent-soft px-3.5 py-3 text-[14.5px] leading-relaxed break-words whitespace-pre-wrap text-ink">
        {message.content}
      </div>
    </article>
  )
}

interface AssistantMessageProps {
  message: ChatMessage
  streaming: boolean
  onActivateSource: (n: number) => void
}

// The page owns the inspector selection (task 10.6); this message keeps its own
// inline panel state for narrow screens. Stop lives in the composer.
function AssistantMessage({ message, streaming, onActivateSource }: AssistantMessageProps) {
  const sources = message.sources ?? []
  const [sourcesOpen, setSourcesOpen] = useState(false)
  const [expandedSources, setExpandedSources] = useState<number[]>([])
  const [activeSource, setActiveSource] = useState<number | null>(null)
  const sourceRefs = useRef(new Map<number, HTMLLIElement>())

  const citationIndex = buildCitationIndex(sources)
  const content = linkCitations(message.content, citationIndex)
  const waiting = streaming && message.content === '' && !message.error
  // A stream stopped before any token has nothing to put in the bubble.
  const hasBody = message.content !== '' || waiting || Boolean(message.error) || sources.length > 0

  useEffect(() => {
    if (activeSource === null || !sourcesOpen) {
      return
    }
    sourceRefs.current
      .get(activeSource)
      ?.scrollIntoView({ block: 'nearest', behavior: 'smooth' })
  }, [activeSource, sourcesOpen])

  function handleCitation(n: number) {
    setSourcesOpen(true)
    setExpandedSources((current) =>
      current.includes(n) ? current : [...current, n],
    )
    setActiveSource(n)
    onActivateSource(n)
  }

  function handleToggleSource(n: number) {
    setExpandedSources((current) =>
      current.includes(n) ? current.filter((item) => item !== n) : [...current, n],
    )
  }

  function registerSource(n: number, element: HTMLLIElement | null) {
    if (element) {
      sourceRefs.current.set(n, element)
    } else {
      sourceRefs.current.delete(n)
    }
  }

  // Never show a number before the sources event arrives.
  let searched = ''
  if (message.sources) {
    searched = ` · buscou em ${plural(sources.length, 'dispositivo', 'dispositivos')}`
  } else if (streaming) {
    searched = ' · buscando nas leis…'
  }

  return (
    <article className="flex items-start gap-2.5">
      <div className="mt-0.5 grid size-6 shrink-0 place-items-center rounded-md bg-accent-soft text-[9px] font-bold tracking-wide text-accent-ink">
        LR
      </div>
      <div className="min-w-0 flex-1">
        <p className="mb-1.5 text-[11px] text-faint">
          <b className="font-semibold text-muted">Lei RAG</b>
          {searched}
        </p>
        {hasBody ? (
          <div className="rounded-[10px] rounded-bl-[4px] border border-line bg-surface px-3.5 py-3 text-[14.5px] leading-[1.65] text-ink">
            {message.content ? (
              <MarkdownText text={content} onCitationClick={handleCitation} />
            ) : null}
            {waiting ? <p className="text-[13.5px] text-muted">Buscando nas leis…</p> : null}
            {message.error ? (
              <p role="alert" className={`text-sm text-danger ${message.content ? 'mt-2' : ''}`}>
                {message.error}
              </p>
            ) : null}
            <div className="inline-sources">
              <SourcesPanel
                sources={sources}
                open={sourcesOpen}
                expanded={expandedSources}
                active={activeSource}
                onToggleOpen={() => setSourcesOpen((open) => !open)}
                onToggleSource={handleToggleSource}
                onSelectSource={handleCitation}
                registerSource={registerSource}
              />
            </div>
          </div>
        ) : null}
        {message.isFollowUp && message.standaloneQuestion ? (
          <p className="mt-2 text-[11px] text-faint">
            Busca: <span className="text-muted">{message.standaloneQuestion}</span>
          </p>
        ) : null}
        {message.stopped && !message.error ? (
          <p className="mt-2 text-[11px] text-faint">Resposta interrompida.</p>
        ) : null}
      </div>
    </article>
  )
}
