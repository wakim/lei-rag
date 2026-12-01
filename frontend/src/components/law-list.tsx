import type { LawFilterStatus, LawSummary } from '../lib/laws'
import { CheckIcon } from './icons'

interface LawListProps {
  laws: LawSummary[]
  selected: ReadonlySet<string>
  status: LawFilterStatus
  onToggle: (slug: string) => void
  onRetry: () => void
}

// LawList is the law filter as a vertical checklist in the rail. The counts are
// indexed chunks, not articles (D2). It renders no DOM ids because the rail is
// rendered twice (desktop + drawer).
export function LawList({ laws, selected, status, onToggle, onRetry }: LawListProps) {
  return (
    <section aria-label="Leis">
      <p className="mb-[7px] flex items-center justify-between gap-2 px-1 text-[10px] tracking-[0.13em] text-faint uppercase">
        Leis
        {status === 'ready' && laws.length > 0 ? (
          <span className="text-[10.5px] tracking-normal normal-case">
            {selected.size} de {laws.length}
          </span>
        ) : null}
      </p>

      {status === 'loading' ? <p className="px-1 text-[12px] text-faint">carregando…</p> : null}
      {status === 'error' ? (
        <p className="px-1 text-[12px] text-danger">
          não foi possível carregar.{' '}
          <button
            type="button"
            onClick={onRetry}
            className="focus-ring rounded-sm font-medium text-accent underline underline-offset-2 hover:text-ink"
          >
            Tentar novamente
          </button>
        </p>
      ) : null}
      {status === 'ready' && laws.length === 0 ? (
        <p className="px-1 text-[12px] text-faint">nenhuma lei indexada</p>
      ) : null}

      {laws.length > 0 ? (
        <div className="flex flex-col gap-px">
          {laws.map((law) => {
            const checked = selected.has(law.slug)
            // Keep at least one law selected: an empty laws[] means "all laws"
            // to the API, so the UI never produces that ambiguous state.
            const locked = checked && selected.size === 1
            const chunks = `${law.chunk_count} trechos indexados`
            return (
              <button
                key={law.slug}
                type="button"
                role="checkbox"
                aria-checked={checked}
                aria-label={`${law.title}, ${chunks}`}
                data-law={law.slug}
                disabled={locked}
                title={locked ? 'Mantenha ao menos uma lei selecionada' : law.title}
                onClick={() => onToggle(law.slug)}
                className={`focus-ring flex w-full items-center gap-2 rounded-[5px] px-[5px] py-[5px] text-left text-[12.5px] transition-colors duration-150 hover:bg-surface/60 disabled:cursor-not-allowed disabled:opacity-60 ${
                  checked ? 'text-ink' : 'text-faint'
                }`}
              >
                <span
                  className={`grid size-[14px] shrink-0 place-items-center rounded-[3px] border ${
                    checked ? 'border-accent bg-accent text-on-accent' : 'border-line-strong'
                  }`}
                >
                  {checked ? <CheckIcon className="size-[9px]" /> : null}
                </span>
                <span className="min-w-0 flex-1 truncate">{law.short_name}</span>
                <span title={chunks} className="text-[10.5px] text-faint tabular-nums">
                  {law.chunk_count}
                </span>
              </button>
            )
          })}
        </div>
      ) : null}
    </section>
  )
}
