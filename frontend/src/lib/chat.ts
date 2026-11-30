import type { AskHistoryEntry } from './ask'

export interface ChatMessage {
  id: string
  role: 'user' | 'assistant'
  content: string
  standaloneQuestion?: string
  isFollowUp?: boolean
  stopped?: boolean
  error?: string
}

export function historyFrom(messages: ChatMessage[]): AskHistoryEntry[] {
  return messages
    .filter((message) => message.content.trim() !== '')
    .map((message) => ({ role: message.role, content: message.content }))
}
