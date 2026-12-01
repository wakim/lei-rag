import type { ChatMessage } from './chat'
import { citationKey } from './lawref'

export function plural(count: number, singular: string, pluralForm: string): string {
  return `${count} ${count === 1 ? singular : pluralForm}`
}

// Counts distinct law/article pairs across every answer of a conversation.
export function countUniqueSources(messages: ChatMessage[]): number {
  const keys = new Set<string>()
  for (const message of messages) {
    for (const source of message.sources ?? []) {
      keys.add(citationKey(source.law, source.article))
    }
  }
  return keys.size
}
