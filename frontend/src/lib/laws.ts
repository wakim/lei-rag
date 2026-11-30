export type LawFilterStatus = 'loading' | 'ready' | 'error'

export interface LawSummary {
  slug: string
  short_name: string
  title: string
  chunk_count: number
}

interface LawsResponse {
  laws?: unknown
}

function isLawSummary(value: unknown): value is LawSummary {
  if (typeof value !== 'object' || value === null) {
    return false
  }
  const law = value as Record<string, unknown>
  return (
    typeof law.slug === 'string' &&
    typeof law.short_name === 'string' &&
    typeof law.title === 'string' &&
    typeof law.chunk_count === 'number'
  )
}

// fetchLaws loads the indexed laws from GET /api/laws.
export async function fetchLaws(signal?: AbortSignal): Promise<LawSummary[]> {
  const baseURL = import.meta.env.VITE_API_URL
  if (!baseURL) {
    throw new Error('VITE_API_URL não está configurada.')
  }

  const response = await fetch(`${baseURL.replace(/\/+$/, '')}/api/laws`, {
    mode: 'cors',
    signal,
  })
  if (!response.ok) {
    throw new Error(`Falha ao carregar as leis (HTTP ${response.status}).`)
  }

  const body = (await response.json()) as LawsResponse
  if (!Array.isArray(body.laws)) {
    throw new Error('Resposta inválida de /api/laws.')
  }
  return body.laws.filter(isLawSummary)
}

// lawFilterPayload returns the laws[] value for one ask request. With every law
// selected the API would filter to the whole corpus, which is the same as no
// filter, so the payload is empty and retrieval keeps its unfiltered path. The
// filter UI prevents an empty selection.
export function lawFilterPayload(
  laws: LawSummary[],
  selected: ReadonlySet<string>,
): string[] {
  if (selected.size === 0 || selected.size >= laws.length) {
    return []
  }
  return laws.filter((law) => selected.has(law.slug)).map((law) => law.slug)
}
