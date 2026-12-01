import type { ChatMessage } from './chat'
import { citationKey } from './lawref'

const scoreFormat = new Intl.NumberFormat('pt-BR', {
  minimumFractionDigits: 3,
  maximumFractionDigits: 3,
})

// Formats a cosine similarity as "0,842". Callers show "busca textual" for a 0 score.
export function formatScore(score: number): string {
  return scoreFormat.format(score)
}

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
