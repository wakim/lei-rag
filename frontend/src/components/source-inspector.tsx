import type { ChatMessage } from '../lib/chat'
import { formatScore } from '../lib/format'

interface SourceInspectorProps {
  message: ChatMessage | null // the message that owns the active source
  activeN: number | null
  onSelect: (n: number) => void
}

// Right column on wide screens (>= 1120 px; hidden below by `.inspector` in
// styles.css). Shows the full text of the active source and lets the user
// switch to the other sources of the same answer.
export function SourceInspector({ message, activeN, onSelect }: SourceInspectorProps) {
  const sources = message?.sources ?? []
  // Never show a source that is not part of the owning message.
  const active = sources.find((source) => source.n === activeN) ?? null
  const others = active ? sources.filter((source) => source.n !== active.n) : []

  return (
    <aside
      aria-label="Fonte ativa"
      className="inspector scroll-thin flex min-h-0 flex-col gap-3.5 overflow-y-auto border-l border-line bg-surface p-4"
    >
      <div className="flex items-center justify-between gap-2">
        <p className="text-[10px] tracking-[0.13em] text-faint uppercase">Fonte ativa</p>
        {active ? (
          <span className="rounded bg-accent-soft px-1.5 py-0.5 text-[10px] font-semibold text-accent-ink">
            {active.score > 0 ? `similaridade ${formatScore(active.score)}` : 'busca textual'}
          </span>
        ) : null}
      </div>

      {active ? (
        <>
          <div>
            <p className="font-serif text-[17px] leading-tight font-semibold text-ink">
              {active.law} · {active.article}
            </p>
            {active.path ? (
              <p className="mt-[3px] text-[11px] text-faint">{active.path}</p>
            ) : null}
          </div>

          <p className="rounded-lg border border-line bg-canvas/55 p-3 text-[13px] leading-[1.66] whitespace-pre-wrap text-muted">
            {active.content}
          </p>

          {active.url ? (
            <a
              href={active.url}
              target="_blank"
              rel="noreferrer"
              className="focus-ring self-start border-b border-accent/35 pb-px text-[11.5px] text-accent transition-colors duration-150 hover:text-ink"
            >
              Abrir no Planalto ↗
            </a>
          ) : null}

          {others.length > 0 ? (
            <>
              <div className="h-px shrink-0 bg-line" />
              <div>
                <p className="mb-[7px] text-[10px] tracking-[0.13em] text-faint uppercase">
                  Outras fontes
                </p>
                <div className="flex flex-col gap-0.5">
                  {others.map((source) => (
                    <button
                      key={source.n}
                      type="button"
                      onClick={() => onSelect(source.n)}
                      className="focus-ring flex items-center gap-2 rounded-md px-2 py-[7px] text-left text-[12px] text-muted transition-colors duration-150 hover:bg-canvas hover:text-ink"
                    >
                      <span className="grid size-[18px] shrink-0 place-items-center rounded border border-line bg-canvas text-[10px] font-semibold tabular-nums">
                        {source.n}
                      </span>
                      <span className="min-w-0 truncate">
                        {source.law} · {source.article}
                      </span>
                    </button>
                  ))}
                </div>
              </div>
            </>
          ) : null}
        </>
      ) : (
        <div className="grid flex-1 place-items-center rounded-lg border border-dashed border-line-strong p-4 text-center">
          <div>
            <p className="text-[13px] text-muted">Selecione uma citação para ver o dispositivo.</p>
            <p className="mt-1 text-[11px] text-faint">
              Clique em uma citação na resposta ou em uma fonte da lista.
            </p>
          </div>
        </div>
      )}
    </aside>
  )
}
