import type { AskSource } from './ask'
import { citationKey } from './lawref'

const BRACKET_RE = /\[([^\[\]\n]{1,200})\]/g
const ARTICLE_LABEL_RE = /^art(?:igo)?\.?\s*[0-9]/i

export function buildCitationIndex(sources: AskSource[]): Map<string, number> {
  const index = new Map<string, number>()
  for (const source of sources) {
    const key = citationKey(source.law, source.article)
    if (!index.has(key)) {
      index.set(key, source.n)
    }
  }
  return index
}

// linkCitations turns a matching [LAW, art. N] into a Markdown link to the
// matching source. Unmatched citations and ordinary Markdown links stay as is.
export function linkCitations(text: string, index: Map<string, number>): string {
  if (index.size === 0) {
    return text
  }

  return text.replace(
    BRACKET_RE,
    (match: string, inner: string, offset: number, whole: string) => {
      const before = offset > 0 ? whole[offset - 1] : ''
      const after = offset + match.length < whole.length ? whole[offset + match.length] : ''
      if (before === '!' || after === '(') {
        return match
      }

      const comma = inner.indexOf(',')
      if (comma === -1) {
        return match
      }

      const law = inner.slice(0, comma).trim()
      const article = inner.slice(comma + 1).trim()
      if (!ARTICLE_LABEL_RE.test(article)) {
        return match
      }

      const n = index.get(citationKey(law, article))
      if (n === undefined) {
        return match
      }

      const label = match.replace(/[[\]]/g, '\\$&')
      return `[${label}](#fonte-${n})`
    },
  )
}
