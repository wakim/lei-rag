import { createFileRoute } from '@tanstack/react-router'
import { useCallback, useEffect, useRef, useState } from 'react'
import type { FormEvent, KeyboardEvent } from 'react'

import { ChatThread } from '../components/chat-thread'
import { Composer } from '../components/composer'
import { ConversationRail } from '../components/conversation-rail'
import { MenuIcon } from '../components/icons'
import { SourceInspector } from '../components/source-inspector'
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
import { countUniqueSources, plural } from '../lib/format'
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
  const [hydrated, setHydrated] = useState(false)
  // Set when a question is sent, so opening or restoring a conversation never
  // rewrites it (and never bumps its date).
  const dirtyRef = useRef(false)
  // Source shown in the inspector (task 10.6): which answer owns it and its number.
  const [activeSource, setActiveSource] = useState<{ messageId: string; n: number } | null>(
    null,
  )

  const abortRef = useRef<AbortController | null>(null)
  const bottomRef = useRef<HTMLDivElement>(null)
  const scrollRef = useRef<HTMLDivElement>(null)
  const stickToBottomRef = useRef(true)
  const textareaRef = useRef<HTMLTextAreaElement>(null)
  // Mobile drawer (< 880 px) that holds a second ConversationRail.
  const railDialogRef = useRef<HTMLDialogElement>(null)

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
    setActiveSource(null) // let the new answer's first source take over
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
          onSources: (sources) => {
            patchMessage(assistantId, (message) => ({
              ...message,
              sources,
            }))
            if (sources.length > 0) {
              // Never override a source the user already picked.
              setActiveSource((current) => current ?? { messageId: assistantId, n: sources[0].n })
            }
          },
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
    setActiveSource(null)
    stickToBottomRef.current = true
    textareaRef.current?.focus()
  }

  function openStored(conversation: StoredConversation) {
    dirtyRef.current = false
    setConversationId(conversation.id)
    setMessages(restoreMessages(conversation.messages))
    setSummary(conversation.summary ?? '')
    setSummarizedCount(conversation.summarizedCount ?? 0)
    setActiveSource(null)
    stickToBottomRef.current = true
  }

  function handleOpenConversation(id: string) {
    if (streaming) {
      return
    }
    const conversation = conversations.find((item) => item.id === id)
    if (conversation) {
      openStored(conversation)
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

  function handlePickQuestion(question: string) {
    setInput(question)
    textareaRef.current?.focus()
  }

  function handleActivateSource(messageId: string, n: number) {
    setActiveSource({ messageId, n })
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

  function openRail() {
    const dialog = railDialogRef.current
    if (dialog && !dialog.open) {
      dialog.showModal()
    }
  }

  function closeRail() {
    railDialogRef.current?.close()
  }

  function handleScroll() {
    const element = scrollRef.current
    if (!element) {
      return
    }
    stickToBottomRef.current =
      element.scrollHeight - element.scrollTop - element.clientHeight < 80
  }

  const title = messages.length > 0 ? conversationTitle(messages) : 'Nova consulta'
  const userTurns = messages.filter((message) => message.role === 'user').length

  const activeMessage = activeSource
    ? (messages.find((message) => message.id === activeSource.messageId) ?? null)
    : lastAssistantWithSources(messages)
  const activeN = activeSource?.n ?? activeMessage?.sources?.[0]?.n ?? null

  return (
    <div className="flex h-dvh flex-col overflow-hidden bg-canvas text-ink">
      <div className="workspace-grid min-h-0 flex-1">
        <aside className="rail-desktop scroll-thin min-h-0 overflow-y-auto border-r border-line bg-rail">
          <ConversationRail
            conversations={conversations}
            activeId={conversationId}
            hasMessages={messages.length > 0}
            streaming={streaming}
            laws={laws}
            selected={selectedLaws}
            lawsStatus={lawsStatus}
            onNewConversation={handleNewConversation}
            onToggleLaw={handleToggleLaw}
            onRetryLaws={handleRetryLaws}
            onOpenConversation={handleOpenConversation}
            onDeleteConversation={handleDeleteConversation}
          />
        </aside>

        <main className="flex min-h-0 min-w-0 flex-col bg-canvas">
          <header className="flex shrink-0 items-center justify-between gap-4 border-b border-line bg-surface px-[26px] py-3 max-[639px]:px-4">
            <div className="flex min-w-0 items-center gap-2">
              <button
                type="button"
                onClick={openRail}
                aria-label="Abrir painel de conversas"
                title="Abrir painel de conversas"
                className="focus-ring -ml-1 grid size-8 shrink-0 place-items-center rounded-md text-muted transition-colors duration-150 hover:bg-canvas hover:text-ink min-[880px]:hidden"
              >
                <MenuIcon className="size-[18px]" />
              </button>
              <div className="min-w-0">
                <p className="max-w-[52vw] truncate text-[13.5px] font-semibold text-ink" title={title}>
                  {title}
                </p>
                {messages.length > 0 ? (
                  <p className="mt-0.5 text-[11px] text-faint max-[560px]:hidden">
                    {plural(userTurns, 'pergunta', 'perguntas')} ·{' '}
                    {plural(countUniqueSources(messages), 'fonte', 'fontes')}
                  </p>
                ) : null}
              </div>
            </div>
            <div className="flex shrink-0 items-center gap-3.5 text-[11.5px] text-muted">
              {lawsStatus === 'ready' && laws.length > 0 ? (
                <span className="max-[560px]:hidden">
                  <span className="mr-1.5 inline-block size-[5px] rounded-full bg-accent align-[1px]" />
                  {selectedLaws.size} de {laws.length} leis
                </span>
              ) : null}
              <ThemeToggle />
            </div>
          </header>
          <ChatThread
            messages={messages}
            streaming={streaming}
            onPickQuestion={handlePickQuestion}
            scrollRef={scrollRef}
            bottomRef={bottomRef}
            onScroll={handleScroll}
            onActivateSource={handleActivateSource}
          />

          <Composer
            value={input}
            streaming={streaming}
            laws={laws}
            selectedCount={selectedLaws.size}
            textareaRef={textareaRef}
            onChange={setInput}
            onStop={handleStop}
            onSubmit={handleSubmit}
            onKeyDown={handleKeyDown}
          />
        </main>

        <SourceInspector
          message={activeMessage}
          activeN={activeN}
          onSelect={(n) => {
            if (activeMessage) {
              handleActivateSource(activeMessage.id, n)
            }
          }}
        />
      </div>

      {/* Drawer for < 880 px: native modal dialog (focus trap, Esc, inert page).
          A click on the dialog element itself is a click on the backdrop. */}
      <dialog
        ref={railDialogRef}
        aria-label="Conversas e leis"
        className="rail-dialog"
        onClick={(event) => {
          if (event.target === event.currentTarget) {
            closeRail()
          }
        }}
      >
        <div className="scroll-thin h-full overflow-y-auto">
          <ConversationRail
            conversations={conversations}
            activeId={conversationId}
            hasMessages={messages.length > 0}
            streaming={streaming}
            laws={laws}
            selected={selectedLaws}
            lawsStatus={lawsStatus}
            onToggleLaw={handleToggleLaw}
            onRetryLaws={handleRetryLaws}
            onNewConversation={() => {
              closeRail()
              handleNewConversation()
            }}
            onOpenConversation={(id) => {
              closeRail()
              handleOpenConversation(id)
            }}
            onDeleteConversation={(id) => {
              closeRail()
              handleDeleteConversation(id)
            }}
            onClose={closeRail}
          />
        </div>
      </dialog>
    </div>
  )
}

// The newest answer that has sources; the inspector falls back to it when
// nothing is selected. (Array.prototype.findLast is not in the ES2022 lib.)
function lastAssistantWithSources(messages: ChatMessage[]): ChatMessage | null {
  for (let i = messages.length - 1; i >= 0; i -= 1) {
    const message = messages[i]
    if (message.role === 'assistant' && message.sources?.length) return message
  }
  return null
}

function isAbortError(error: unknown): boolean {
  return (
    typeof error === 'object' &&
    error !== null &&
    'name' in error &&
    error.name === 'AbortError'
  )
}
