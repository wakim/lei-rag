import type { RefObject } from 'react'

import type { ChatMessage } from '../lib/chat'
import { ChatMessageView } from './chat-message'

interface ChatThreadProps {
  messages: ChatMessage[]
  streaming: boolean
  onPickQuestion: (question: string) => void
  scrollRef: RefObject<HTMLDivElement | null>
  bottomRef: RefObject<HTMLDivElement | null>
  onScroll: () => void
  onActivateSource: (messageId: string, n: number) => void
}

// ChatThread is the scrolling message list of the center column. The page owns
// the refs and the stick-to-bottom logic; this component only renders.
export function ChatThread({
  messages,
  streaming,
  onPickQuestion,
  scrollRef,
  bottomRef,
  onScroll,
  onActivateSource,
}: ChatThreadProps) {
  const lastId = messages[messages.length - 1]?.id
  return (
    <div ref={scrollRef} onScroll={onScroll} className="scroll-thin min-h-0 flex-1 overflow-y-auto">
      <div className="mx-auto flex min-h-full w-full max-w-[720px] flex-col gap-[22px] px-[26px] pt-[26px] pb-2">
        {messages.length === 0 ? (
          <EmptyState onPickQuestion={onPickQuestion} />
        ) : (
          messages.map((message) => (
            <ChatMessageView
              key={message.id}
              message={message}
              streaming={streaming && message.id === lastId}
              onActivateSource={(n) => onActivateSource(message.id, n)}
            />
          ))
        )}
        <div ref={bottomRef} />
      </div>
    </div>
  )
}

const EXAMPLE_QUESTIONS = [
  'Posso devolver um produto comprado pela internet?',
  'Quanto tempo dura o aviso prévio?',
  'O que a LGPD considera dado pessoal?',
]

// EmptyState fills the thread of a new conversation. An example only fills the
// composer; it never sends.
function EmptyState({ onPickQuestion }: { onPickQuestion: (question: string) => void }) {
  return (
    <div className="mx-auto my-auto flex w-full max-w-[520px] flex-col items-center py-20 text-center">
      <p className="text-[11px] tracking-[0.13em] text-faint uppercase">Consulta de legislação</p>
      <h1 className="mt-3 font-serif text-[28px] leading-tight font-semibold text-ink">
        Pergunte sobre as leis federais brasileiras
      </h1>
      <p className="mt-3 text-[14px] leading-relaxed text-muted">
        Respostas com base na Constituição Federal, CDC, CLT, Código Civil, Código Penal, LGPD,
        ECA e Lei do Inquilinato.
      </p>
      <div className="mt-6 flex w-full flex-col gap-2">
        {EXAMPLE_QUESTIONS.map((question) => (
          <button
            key={question}
            type="button"
            onClick={() => onPickQuestion(question)}
            className="focus-ring rounded-[7px] border border-line bg-surface px-3.5 py-2.5 text-left text-[13px] text-muted transition-colors duration-150 hover:border-accent hover:text-ink"
          >
            {question}
          </button>
        ))}
      </div>
    </div>
  )
}
