import type { ChatMessage } from './chat'

// Conversations are kept only in this browser (PLAN §9, task 9.8). The API
// stays stateless: reopening a conversation just restores the messages the
// client sends back as history.
const STORAGE_KEY = 'lei-rag:conversations:v1'
const MAX_CONVERSATIONS = 50
const TITLE_CHARS = 80

export interface StoredConversation {
  id: string
  title: string
  updatedAt: number
  messages: ChatMessage[]
  // Rolling summary of messages that left the history window (task 9.9) and
  // how many non-empty messages it already covers.
  summary?: string
  summarizedCount?: number
}

export function conversationTitle(messages: ChatMessage[]): string {
  const first = messages.find((message) => message.role === 'user')?.content.trim() ?? ''
  if (first.length <= TITLE_CHARS) {
    return first || 'Conversa sem título'
  }
  return `${first.slice(0, TITLE_CHARS - 1)}…`
}

export function loadConversations(): StoredConversation[] {
  if (typeof window === 'undefined') {
    return []
  }
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY)
    if (!raw) {
      return []
    }
    const parsed: unknown = JSON.parse(raw)
    if (!Array.isArray(parsed)) {
      return []
    }
    return parsed.filter(isStoredConversation).sort((a, b) => b.updatedAt - a.updatedAt)
  } catch {
    return []
  }
}

// saveConversation upserts one conversation and returns the new list, newest
// first. When storage is full, the oldest conversations are dropped until the
// write fits; if even one does not fit, the list is returned unchanged.
export function saveConversation(conversation: StoredConversation): StoredConversation[] {
  const others = loadConversations().filter((item) => item.id !== conversation.id)
  const list = [conversation, ...others].slice(0, MAX_CONVERSATIONS)
  while (list.length > 0) {
    try {
      window.localStorage.setItem(STORAGE_KEY, JSON.stringify(list))
      return list
    } catch {
      if (list.length === 1) {
        break
      }
      list.pop()
    }
  }
  return loadConversations()
}

export function deleteConversation(id: string): StoredConversation[] {
  const list = loadConversations().filter((item) => item.id !== id)
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(list))
  } catch {
    // A failed write keeps the previous list.
    return loadConversations()
  }
  return list
}

// The active conversation id is stored separately so a reload reopens it.
const ACTIVE_KEY = 'lei-rag:active-conversation:v1'

export function loadActiveId(): string | null {
  if (typeof window === 'undefined') {
    return null
  }
  try {
    return window.localStorage.getItem(ACTIVE_KEY)
  } catch {
    return null
  }
}

export function saveActiveId(id: string): void {
  try {
    window.localStorage.setItem(ACTIVE_KEY, id)
  } catch {
    // Storage unavailable: a reload simply starts a new conversation.
  }
}

// restoreMessages marks an assistant message left empty by an interrupted
// stream (for example a reload mid-answer) as stopped, so it renders as such.
export function restoreMessages(messages: ChatMessage[]): ChatMessage[] {
  return messages.map((message) =>
    message.role === 'assistant' && message.content === '' && !message.error
      ? { ...message, stopped: true }
      : message,
  )
}

function isStoredConversation(value: unknown): value is StoredConversation {
  if (value === null || typeof value !== 'object') {
    return false
  }
  const item = value as Partial<StoredConversation>
  return (
    typeof item.id === 'string' &&
    typeof item.title === 'string' &&
    typeof item.updatedAt === 'number' &&
    Array.isArray(item.messages) &&
    item.messages.every(
      (message) =>
        message !== null &&
        typeof message === 'object' &&
        typeof message.id === 'string' &&
        (message.role === 'user' || message.role === 'assistant') &&
        typeof message.content === 'string',
    )
  )
}
