import type { AskSource } from '../lib/ask'

interface SourcesPanelProps {
  sources: AskSource[]
  open: boolean
  expanded: number[]
  active: number | null
  onToggleOpen: () => void
  onToggleSource: (n: number) => void
  registerSource: (n: number, element: HTMLLIElement | null) => void
}

export function SourcesPanel({
  sources,
  open,
  expanded,
  active,
  onToggleOpen,
  onToggleSource,
  registerSource,
}: SourcesPanelProps) {
  if (sources.length === 0) {
    return null
  }

  return (
    <section className="mt-3 border-t border-stone-200 pt-2">
      <button
        type="button"
        onClick={onToggleOpen}
        aria-expanded={open}
        className="text-xs font-medium text-stone-600 underline underline-offset-2 hover:text-stone-900"
      >
        {open ? 'Ocultar fontes' : 'Mostrar fontes'} ({sources.length})
      </button>
      {open ? (
        <ol className="mt-2 space-y-2" aria-label="Fontes consultadas">
          {sources.map((source) => {
            const isExpanded = expanded.includes(source.n)
            return (
              <li
                key={source.n}
                ref={(element) => registerSource(source.n, element)}
                className={`scroll-mt-4 rounded-lg border px-3 py-2 transition-colors ${
                  active === source.n
                    ? 'border-emerald-400 bg-emerald-50/60'
                    : 'border-stone-200 bg-stone-50/60'
                }`}
              >
                <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
                  <p className="text-sm font-medium text-stone-900">
                    <span className="mr-1 text-stone-400">{source.n}.</span>
                    {source.law}, {source.article}
                  </p>
                  <span className="text-xs text-stone-500">score {source.score.toFixed(3)}</span>
                </div>
                {source.path ? (
                  <p className="mt-0.5 text-xs leading-5 text-stone-500">{source.path}</p>
                ) : null}
                <div className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs">
                  <button
                    type="button"
                    onClick={() => onToggleSource(source.n)}
                    aria-expanded={isExpanded}
                    className="font-medium text-stone-700 underline underline-offset-2 hover:text-stone-900"
                  >
                    {isExpanded ? 'Ocultar trecho' : 'Ver trecho'}
                  </button>
                  {source.url ? (
                    <a
                      href={source.url}
                      target="_blank"
                      rel="noreferrer"
                      className="font-medium text-emerald-800 underline underline-offset-2 hover:text-emerald-950"
                    >
                      Abrir no Planalto
                    </a>
                  ) : null}
                </div>
                {isExpanded ? (
                  <p className="mt-2 whitespace-pre-wrap border-t border-stone-200 pt-2 text-sm leading-relaxed text-stone-700">
                    {source.content}
                  </p>
                ) : null}
              </li>
            )
          })}
        </ol>
      ) : null}
    </section>
  )
}
