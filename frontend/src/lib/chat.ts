import type { AskHistoryEntry, AskSource } from './ask'

export interface ChatMessage {
  id: string
  role: 'user' | 'assistant'
  content: string
  standaloneQuestion?: string
  isFollowUp?: boolean
  stopped?: boolean
  error?: string
  sources?: AskSource[]
}

// The API reads at most this many recent history messages and rejects a
// message longer than this many characters, so the client never sends more.
// The server still keeps only its own HISTORY_TURNS window.
const MAX_HISTORY_MESSAGES = 20
const MAX_HISTORY_CONTENT_CHARS = 4000

export function historyFrom(messages: ChatMessage[]): AskHistoryEntry[] {
  return messages
    .filter((message) => message.content.trim() !== '')
    .slice(-MAX_HISTORY_MESSAGES)
    .map((message) => ({
      role: message.role,
      content: message.content.slice(0, MAX_HISTORY_CONTENT_CHARS),
    }))
}
