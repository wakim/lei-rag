import type { ChatMessage } from '../lib/chat'
import { MarkdownText } from './markdown'

interface ChatMessageViewProps {
  message: ChatMessage
  streaming: boolean
  onStop: () => void
}

export function ChatMessageView({ message, streaming, onStop }: ChatMessageViewProps) {
  if (message.role === 'user') {
    return (
      <article className="flex justify-end">
        <div className="max-w-[85%] whitespace-pre-wrap break-words rounded-2xl bg-stone-900 px-4 py-2.5 text-[15px] leading-relaxed text-white">
          {message.content}
        </div>
      </article>
    )
  }

  const waiting = streaming && message.content === '' && !message.error

  return (
    <article className="flex justify-start">
      <div className="max-w-full rounded-2xl border border-stone-200 bg-white px-4 py-3 text-[15px] text-stone-800">
        <p className="mb-1 text-xs font-medium text-stone-500">Lei RAG</p>
        {message.content ? <MarkdownText text={message.content} /> : null}
        {waiting ? <p className="text-sm text-stone-500">Buscando nas leis…</p> : null}
        {message.stopped ? (
          <p className="mt-2 text-xs text-stone-500">Resposta interrompida.</p>
        ) : null}
        {message.error ? (
          <p role="alert" className="mt-2 text-sm text-red-700">
            {message.error}
          </p>
        ) : null}
        {message.isFollowUp && message.standaloneQuestion ? (
          <p className="mt-3 border-t border-stone-200 pt-2 text-xs text-stone-500">
            Busca: <span className="text-stone-700">{message.standaloneQuestion}</span>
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
      </div>
    </article>
  )
}
