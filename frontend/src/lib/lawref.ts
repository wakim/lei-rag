// TypeScript port of backend/internal/lawref.NormalizeArticle. Keep both in sync.
const CANONICAL_ARTICLE_RE = /^Art\. ([0-9]+)(?:-([A-Z]+(?:-[A-Z]+)*))?$/
const ARTICLE_RE =
  /^(?:Art\.\s*|artigo\s+)(\d{1,3}(?:\.\d{3})*)(?:\s*(?:º|o|°))?(?:-\s*([A-Za-z]+))?\s*\.?$/i

export function normalizeArticle(label: string): string {
  const trimmed = label.trim()

  // Parsed ids are already canonical. Accept them directly so ungrouped
  // thousands (Art. 1000) and compound suffixes (Art. 18-A-ADCT) round-trip.
  if (CANONICAL_ARTICLE_RE.test(trimmed)) {
    return trimmed
  }

  const match = ARTICLE_RE.exec(trimmed)
  if (!match) {
    return ''
  }

  const number = match[1].replaceAll('.', '')
  const suffix = match[2]
  return suffix ? `Art. ${number}-${suffix.toUpperCase()}` : `Art. ${number}`
}

export function normalizeLaw(law: string): string {
  return law.trim().replace(/\s+/g, ' ').toLocaleLowerCase('pt-BR')
}

export function citationKey(law: string, article: string): string {
  return `${normalizeLaw(law)}|${normalizeArticle(article)}`
}
