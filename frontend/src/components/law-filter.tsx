import type { LawFilterStatus, LawSummary } from '../lib/laws'

interface LawFilterProps {
  laws: LawSummary[]
  selected: ReadonlySet<string>
  status: LawFilterStatus
  onToggle: (slug: string) => void
  onRetry: () => void
}

export function LawFilter({ laws, selected, status, onToggle, onRetry }: LawFilterProps) {
  return (
    <section aria-label="Filtro de leis" className="mb-2">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5 text-xs">
        <span className="font-medium text-stone-600">Leis:</span>
        {status === 'loading' ? <span className="text-stone-500">carregando…</span> : null}
        {status === 'error' ? (
          <span className="text-red-700">
            não foi possível carregar.{' '}
            <button
              type="button"
              onClick={onRetry}
              className="font-medium underline underline-offset-2 hover:text-red-900"
            >
              Tentar novamente
            </button>
          </span>
        ) : null}
        {status === 'ready' && laws.length === 0 ? (
          <span className="text-stone-500">nenhuma lei indexada</span>
        ) : null}
        {laws.map((law) => {
          const checked = selected.has(law.slug)
          // Keep at least one law selected: an empty laws[] means "all laws"
          // to the API, so the UI never produces that ambiguous state.
          const locked = checked && selected.size === 1
          return (
            <label
              key={law.slug}
              title={locked ? 'Mantenha ao menos uma lei selecionada' : law.title}
              className={`inline-flex items-center gap-1.5 ${
                locked ? 'cursor-not-allowed text-stone-400' : 'cursor-pointer text-stone-700'
              }`}
            >
              <input
                type="checkbox"
                data-law={law.slug}
                checked={checked}
                disabled={locked}
                onChange={() => onToggle(law.slug)}
                className="size-3.5 accent-stone-900 disabled:opacity-50"
              />
              {law.short_name}
            </label>
          )
        })}
        {status === 'ready' && laws.length > 0 ? (
          <span className="text-stone-400">
            {selected.size}/{laws.length}
          </span>
        ) : null}
      </div>
    </section>
  )
}
