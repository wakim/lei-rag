import { useEffect, useRef, useState } from 'react'

import type { ChatMessage } from '../lib/chat'
import { buildCitationIndex, linkCitations } from '../lib/citations'
import { MarkdownText } from './markdown'
import { SourcesPanel } from './sources-panel'

interface ChatMessageViewProps {
  message: ChatMessage
  streaming: boolean
  onStop: () => void
}

export function ChatMessageView({ message, streaming, onStop }: ChatMessageViewProps) {
  if (message.role === 'user') {
    return <UserMessage message={message} />
  }
  return <AssistantMessage message={message} streaming={streaming} onStop={onStop} />
}

function UserMessage({ message }: { message: ChatMessage }) {
  return (
    <article className="flex justify-end">
      <div className="max-w-[85%] whitespace-pre-wrap break-words rounded-2xl bg-stone-900 px-4 py-2.5 text-[15px] leading-relaxed text-white">
        {message.content}
      </div>
    </article>
  )
}

interface AssistantMessageProps {
  message: ChatMessage
  streaming: boolean
  onStop: () => void
}

function AssistantMessage({ message, streaming, onStop }: AssistantMessageProps) {
  const sources = message.sources ?? []
  const [sourcesOpen, setSourcesOpen] = useState(false)
  const [expandedSources, setExpandedSources] = useState<number[]>([])
  const [activeSource, setActiveSource] = useState<number | null>(null)
  const sourceRefs = useRef(new Map<number, HTMLLIElement>())

  const citationIndex = buildCitationIndex(sources)
  const content = linkCitations(message.content, citationIndex)
  const waiting = streaming && message.content === '' && !message.error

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

  return (
    <article className="flex justify-start">
      <div className="min-w-0 max-w-full rounded-2xl border border-stone-200 bg-white px-4 py-3 text-[15px] text-stone-800">
        <p className="mb-1 text-xs font-medium text-stone-500">Lei RAG</p>
        {message.content ? (
          <MarkdownText text={content} onCitationClick={handleCitation} />
        ) : null}
        {waiting ? <p className="text-sm text-stone-500">Buscando nas leis…</p> : null}
        {message.stopped ? (
          <p className="mt-2 text-xs text-stone-500">Resposta interrompida.</p>
        ) : null}
        {message.error ? (
          <p role="alert" className="mt-2 text-sm text-red-700">
            {message.error}
          </p>
        ) : null}
        {streaming ? (
          <button
            type="button"
            onClick={onStop}
            className="mt-3 text-sm font-medium text-stone-600 underline underline-offset-2 hover:text-stone-900"
          >
            Parar
          </button>
        ) : null}
        {message.isFollowUp && message.standaloneQuestion ? (
          <p className="mt-3 border-t border-stone-200 pt-2 text-xs text-stone-500">
            Busca: <span className="text-stone-700">{message.standaloneQuestion}</span>
          </p>
        ) : null}
        <SourcesPanel
          sources={sources}
          open={sourcesOpen}
          expanded={expandedSources}
          active={activeSource}
          onToggleOpen={() => setSourcesOpen((open) => !open)}
          onToggleSource={handleToggleSource}
          registerSource={registerSource}
        />
      </div>
    </article>
  )
}
