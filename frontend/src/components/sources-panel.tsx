import type { AskSource } from '../lib/ask'
import { formatScore } from '../lib/format'

// "inline": the panel inside an answer bubble; it carries the .inline-sources class, so CSS hides
// it at ≥ 1120 px where the source inspector shows the sources instead.
// "block": always visible (used until the inspector renders real sources).
export type SourcesPanelVariant = 'inline' | 'block'

export interface SourcesPanelProps {
  sources: AskSource[]
  open: boolean
  expanded: number[]
  active: number | null
  onToggleOpen: () => void
  onToggleSource: (n: number) => void
  onSelectSource: (n: number) => void
  registerSource: (n: number, element: HTMLLIElement | null) => void
  variant?: SourcesPanelVariant
}

export function SourcesPanel({
  sources,
  open,
  expanded,
  active,
  onToggleOpen,
  onToggleSource,
  onSelectSource,
  registerSource,
  variant = 'block',
}: SourcesPanelProps) {
  if (sources.length === 0) {
    return null
  }

  return (
    <section
      className={`mt-3 border-t border-line pt-2 ${variant === 'inline' ? 'inline-sources' : ''}`}
    >
      <button
        type="button"
        onClick={onToggleOpen}
        aria-expanded={open}
        className="focus-ring rounded-sm text-[11px] font-medium text-muted underline underline-offset-2 transition-colors duration-150 hover:text-ink"
      >
        {open ? 'Ocultar fontes' : 'Mostrar fontes'} ({sources.length})
      </button>
      {open ? (
        <ol className="mt-2 space-y-2" aria-label="Fontes consultadas">
          {sources.map((source) => {
            const isExpanded = expanded.includes(source.n)
            const isActive = active === source.n
            return (
              <li
                key={source.n}
                ref={(element) => registerSource(source.n, element)}
                className={`scroll-mt-4 rounded-lg border px-3 py-2 transition-colors duration-150 ${
                  isActive ? 'border-accent bg-accent-soft/60' : 'border-line bg-canvas/60'
                }`}
              >
                <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
                  <button
                    type="button"
                    onClick={() => onSelectSource(source.n)}
                    aria-current={isActive ? 'true' : undefined}
                    className="focus-ring min-w-0 rounded-sm text-left text-[13px] font-medium text-ink transition-colors duration-150 hover:text-accent-ink"
                  >
                    <span className="mr-1 text-faint">{source.n}.</span>
                    {source.law}, {source.article}
                  </button>
                  <span className="text-[10.5px] text-faint">
                    {source.score > 0 ? `similaridade ${formatScore(source.score)}` : 'busca textual'}
                  </span>
                </div>
                {source.path ? (
                  <p className="mt-0.5 text-[11px] leading-5 text-faint">{source.path}</p>
                ) : null}
                <div className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-[11px]">
                  <button
                    type="button"
                    onClick={() => onToggleSource(source.n)}
                    aria-expanded={isExpanded}
                    className="focus-ring rounded-sm font-medium text-muted underline underline-offset-2 transition-colors duration-150 hover:text-ink"
                  >
                    {isExpanded ? 'Ocultar trecho' : 'Ver trecho'}
                  </button>
                  {source.url ? (
                    <a
                      href={source.url}
                      target="_blank"
                      rel="noreferrer"
                      className="focus-ring rounded-sm font-medium text-accent underline underline-offset-2 transition-colors duration-150 hover:text-ink"
                    >
                      Abrir no Planalto <span aria-hidden="true">↗</span>
                    </a>
                  ) : null}
                </div>
                {isExpanded ? (
                  <p className="mt-2 whitespace-pre-wrap border-t border-line pt-2 text-[13px] leading-relaxed text-muted">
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
