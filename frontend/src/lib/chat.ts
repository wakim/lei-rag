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
  return historyWindow(messages, 0).history
}

// historyWindow skips the first `summarized` non-empty messages (already in the
// rolling summary, task 9.9) and returns the history to send plus the index,
// among non-empty messages, of its first entry. The server's
// summarized_messages count is relative to that index.
export function historyWindow(
  messages: ChatMessage[],
  summarized: number,
): { history: AskHistoryEntry[]; start: number } {
  const eligible = messages.filter((message) => message.content.trim() !== '')
  const start = Math.max(summarized, eligible.length - MAX_HISTORY_MESSAGES, 0)
  return {
    start,
    history: eligible.slice(start).map((message) => ({
      role: message.role,
      content: message.content.slice(0, MAX_HISTORY_CONTENT_CHARS),
    })),
  }
}
