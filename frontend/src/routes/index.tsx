import { createFileRoute } from '@tanstack/react-router'
import { useCallback, useEffect, useRef, useState } from 'react'
import type { FormEvent, KeyboardEvent } from 'react'

import { ChatMessageView } from '../components/chat-message'
import { ConversationList } from '../components/conversation-list'
import { LawFilter } from '../components/law-filter'
import { ThemeToggle } from '../components/theme-toggle'
import { ask, AskError } from '../lib/ask'
import { historyWindow, type ChatMessage } from '../lib/chat'
import {
  conversationTitle,
  deleteConversation,
  loadActiveId,
  loadConversations,
  restoreMessages,
  saveActiveId,
  saveConversation,
} from '../lib/conversations'
import type { StoredConversation } from '../lib/conversations'
import { fetchLaws, lawFilterPayload } from '../lib/laws'
import type { LawFilterStatus, LawSummary } from '../lib/laws'

export const Route = createFileRoute('/')({ component: Home })

function Home() {
  const [messages, setMessages] = useState<ChatMessage[]>([])
  const [input, setInput] = useState('')
  const [streaming, setStreaming] = useState(false)
  const [conversationId, setConversationId] = useState<string>(() => crypto.randomUUID())
  // Rolling summary of older turns and how many non-empty messages it covers
  // (task 9.9). Both stay empty when the API has summarization disabled.
  const [summary, setSummary] = useState('')
  const [summarizedCount, setSummarizedCount] = useState(0)
  const [laws, setLaws] = useState<LawSummary[]>([])
  const [selectedLaws, setSelectedLaws] = useState<Set<string>>(() => new Set())
  const [lawsStatus, setLawsStatus] = useState<LawFilterStatus>('loading')
  // Conversations saved in this browser (task 9.8). Storage is read once after
  // mount (never during SSR) and written whenever a stream is not running.
  const [conversations, setConversations] = useState<StoredConversation[]>([])
  const [showConversations, setShowConversations] = useState(false)
  const [hydrated, setHydrated] = useState(false)
  // Set when a question is sent, so opening or restoring a conversation never
  // rewrites it (and never bumps its date).
  const dirtyRef = useRef(false)

  const abortRef = useRef<AbortController | null>(null)
  const bottomRef = useRef<HTMLDivElement>(null)
  const scrollRef = useRef<HTMLDivElement>(null)
  const stickToBottomRef = useRef(true)
  const textareaRef = useRef<HTMLTextAreaElement>(null)

  const loadLaws = useCallback(async (signal?: AbortSignal) => {
    setLawsStatus('loading')
    try {
      const catalog = await fetchLaws(signal)
      setLaws(catalog)
      setSelectedLaws(new Set(catalog.map((law) => law.slug)))
      setLawsStatus('ready')
    } catch (error) {
      if (isAbortError(error)) {
        return
      }
      setLawsStatus('error')
    }
  }, [])

  useEffect(() => {
    const controller = new AbortController()
    void loadLaws(controller.signal)
    return () => controller.abort()
  }, [loadLaws])

  useEffect(() => {
    const saved = loadConversations()
    setConversations(saved)
    const active = saved.find((conversation) => conversation.id === loadActiveId())
    if (active) {
      openStored(active)
    }
    setHydrated(true)
  }, [])

  useEffect(() => {
    if (!hydrated || streaming) {
      return
    }
    saveActiveId(conversationId)
    if (messages.length === 0 || !dirtyRef.current) {
      return
    }
    dirtyRef.current = false
    setConversations(
      saveConversation({
        id: conversationId,
        title: conversationTitle(messages),
        updatedAt: Date.now(),
        messages,
        summary,
        summarizedCount,
      }),
    )
  }, [hydrated, streaming, conversationId, messages, summary, summarizedCount])

  useEffect(() => {
    const textarea = textareaRef.current
    if (!textarea) {
      return
    }
    const border = textarea.offsetHeight - textarea.clientHeight
    textarea.style.height = 'auto'
    textarea.style.height = `${Math.min(textarea.scrollHeight + border, 160)}px`
  }, [input])

  useEffect(() => {
    if (stickToBottomRef.current) {
      bottomRef.current?.scrollIntoView({ block: 'end' })
    }
  }, [messages])

  function patchMessage(id: string, update: (message: ChatMessage) => ChatMessage) {
    setMessages((current) =>
      current.map((message) => (message.id === id ? update(message) : message)),
    )
  }

  async function handleSend() {
    const question = input.trim()
    if (!question || abortRef.current) {
      return
    }

    const { history, start } = historyWindow(messages, summarizedCount)
    const assistantId = crypto.randomUUID()
    const userMessage: ChatMessage = {
      id: crypto.randomUUID(),
      role: 'user',
      content: question,
    }
    const assistantMessage: ChatMessage = {
      id: assistantId,
      role: 'assistant',
      content: '',
      isFollowUp: messages.length > 0,
    }

    setInput('')
    stickToBottomRef.current = true
    dirtyRef.current = true
    setMessages((current) => [...current, userMessage, assistantMessage])
    setStreaming(true)

    const controller = new AbortController()
    abortRef.current = controller

    try {
      await ask(
        {
          conversation_id: conversationId,
          question,
          history,
          laws: lawFilterPayload(laws, selectedLaws),
          history_summary: summary || undefined,
        },
        {
          onMeta: (meta) => {
            if (meta.history_summary && meta.summarized_messages) {
              setSummary(meta.history_summary)
              setSummarizedCount(start + meta.summarized_messages)
            }
            patchMessage(assistantId, (message) => ({
              ...message,
              standaloneQuestion: meta.standalone_question,
            }))
          },
          onSources: (sources) =>
            patchMessage(assistantId, (message) => ({
              ...message,
              sources,
            })),
          onToken: (text) =>
            patchMessage(assistantId, (message) => ({
              ...message,
              content: message.content + text,
            })),
          onError: (error) =>
            patchMessage(assistantId, (message) => ({ ...message, error })),
        },
        controller.signal,
      )
    } catch (error) {
      if (isAbortError(error)) {
        patchMessage(assistantId, (message) => ({ ...message, stopped: true }))
      } else {
        const text =
          error instanceof AskError ? error.message : 'Não foi possível obter a resposta.'
        patchMessage(assistantId, (message) => ({ ...message, error: text }))
      }
    } finally {
      if (abortRef.current === controller) {
        abortRef.current = null
        setStreaming(false)
      }
    }
  }

  function handleStop() {
    abortRef.current?.abort()
  }

  function handleToggleLaw(slug: string) {
    setSelectedLaws((current) => {
      const next = new Set(current)
      if (next.has(slug)) {
        if (next.size === 1) {
          return current
        }
        next.delete(slug)
      } else {
        next.add(slug)
      }
      return next
    })
  }

  function handleRetryLaws() {
    void loadLaws()
  }

  function handleNewConversation() {
    abortRef.current?.abort()
    abortRef.current = null
    setMessages([])
    setInput('')
    setStreaming(false)
    setConversationId(crypto.randomUUID())
    setSummary('')
    setSummarizedCount(0)
    stickToBottomRef.current = true
    textareaRef.current?.focus()
  }

  function openStored(conversation: StoredConversation) {
    dirtyRef.current = false
    setConversationId(conversation.id)
    setMessages(restoreMessages(conversation.messages))
    setSummary(conversation.summary ?? '')
    setSummarizedCount(conversation.summarizedCount ?? 0)
    stickToBottomRef.current = true
  }

  function handleOpenConversation(id: string) {
    if (streaming) {
      return
    }
    const conversation = conversations.find((item) => item.id === id)
    if (conversation) {
      openStored(conversation)
      setShowConversations(false)
    }
  }

  function handleDeleteConversation(id: string) {
    if (streaming) {
      return
    }
    setConversations(deleteConversation(id))
    if (id === conversationId) {
      handleNewConversation()
    }
  }

  function handleKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing) {
      event.preventDefault()
      void handleSend()
    }
  }

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    void handleSend()
  }

  function handleScroll() {
    const element = scrollRef.current
    if (!element) {
      return
    }
    stickToBottomRef.current =
      element.scrollHeight - element.scrollTop - element.clientHeight < 80
  }

  const lastMessage = messages[messages.length - 1]

  return (
    <div className="flex h-dvh flex-col bg-stone-50 text-stone-900">
      <header className="border-b border-stone-200 bg-white">
        <div className="mx-auto flex w-full max-w-3xl items-center justify-between gap-4 px-4 py-3">
          <div>
            <h1 className="font-serif text-xl font-semibold">Lei RAG</h1>
            <p className="text-xs text-stone-500">Consulta de leis federais brasileiras</p>
          </div>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => setShowConversations((current) => !current)}
              aria-expanded={showConversations}
              className="rounded-lg border border-stone-300 px-3 py-1.5 text-sm font-medium text-stone-700 transition-colors hover:bg-stone-100"
            >
              Conversas ({conversations.length})
            </button>
            <button
              type="button"
              onClick={handleNewConversation}
              disabled={messages.length === 0 && !streaming}
              className="rounded-lg border border-stone-300 px-3 py-1.5 text-sm font-medium text-stone-700 transition-colors hover:bg-stone-100 disabled:cursor-not-allowed disabled:opacity-40"
            >
              Nova conversa
            </button>
            <ThemeToggle />
          </div>
        </div>
      </header>
      {showConversations ? (
        <ConversationList
          conversations={conversations}
          activeId={conversationId}
          disabled={streaming}
          onOpen={handleOpenConversation}
          onDelete={handleDeleteConversation}
        />
      ) : null}

      <main
        ref={scrollRef}
        onScroll={handleScroll}
        className="min-h-0 flex-1 overflow-y-auto"
      >
        <div className="mx-auto flex min-h-full w-full max-w-3xl flex-col gap-5 px-4 py-6">
          {messages.length === 0 ? (
            <EmptyState />
          ) : (
            messages.map((message) => (
              <ChatMessageView
                key={message.id}
                message={message}
                streaming={streaming && message.id === lastMessage?.id}
                onStop={handleStop}
              />
            ))
          )}
          <div ref={bottomRef} />
        </div>
      </main>

      <footer className="border-t border-stone-200 bg-white">
        <div className="mx-auto w-full max-w-3xl px-4 py-3">
          <LawFilter
            laws={laws}
            selected={selectedLaws}
            status={lawsStatus}
            onToggle={handleToggleLaw}
            onRetry={handleRetryLaws}
          />
          <form onSubmit={handleSubmit} className="flex items-end gap-2">
            <textarea
              ref={textareaRef}
              value={input}
              onChange={(event) => setInput(event.target.value)}
              onKeyDown={handleKeyDown}
              rows={1}
              aria-label="Sua pergunta"
              placeholder="Pergunte sobre as leis…"
              className="max-h-40 min-h-11 flex-1 resize-none rounded-xl border border-stone-300 bg-white px-3 py-2.5 text-sm leading-6 outline-none transition-colors placeholder:text-stone-400 focus:border-stone-500 focus:ring-2 focus:ring-stone-200"
            />
            <button
              type="submit"
              disabled={!input.trim() || streaming}
              className="shrink-0 rounded-xl bg-stone-900 px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-stone-700 disabled:cursor-not-allowed disabled:opacity-40"
            >
              Enviar
            </button>
          </form>
          <p className="mt-2 text-center text-xs text-stone-500">
            Respostas informativas; não substituem orientação jurídica.
          </p>
        </div>
      </footer>
    </div>
  )
}

function EmptyState() {
  return (
    <div className="flex flex-1 flex-col items-center justify-center gap-3 text-center">
      <p className="text-sm font-medium text-stone-500">Consulta de legislação</p>
      <h2 className="max-w-lg font-serif text-2xl font-semibold text-stone-900 sm:text-3xl">
        Pergunte sobre as leis federais brasileiras
      </h2>
      <p className="max-w-md text-sm leading-relaxed text-stone-600">
        Respostas com base na Constituição Federal, CDC, CLT, Código Civil, Código Penal, LGPD,
        ECA e Lei do Inquilinato.
      </p>
    </div>
  )
}

function isAbortError(error: unknown): boolean {
  return (
    typeof error === 'object' &&
    error !== null &&
    'name' in error &&
    error.name === 'AbortError'
  )
}
