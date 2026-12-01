import type { LawFilterStatus, LawSummary } from '../lib/laws'
import { PlusIcon } from './icons'
import { LawList } from './law-list'

interface ConversationRailProps {
  hasMessages: boolean
  streaming: boolean
  laws: LawSummary[]
  selected: ReadonlySet<string>
  lawsStatus: LawFilterStatus
  onNewConversation: () => void
  onToggleLaw: (slug: string) => void
  onRetryLaws: () => void
}

// ConversationRail is the left column of the workspace. The conversation list
// moves in here in PLAN 10.7; until then its section is a placeholder. The
// rail is rendered twice later (desktop + drawer), so it must not use DOM ids.
export function ConversationRail({
  hasMessages,
  streaming,
  laws,
  selected,
  lawsStatus,
  onNewConversation,
  onToggleLaw,
  onRetryLaws,
}: ConversationRailProps) {
  return (
    <div className="flex h-full min-h-0 flex-col gap-[18px] p-4">
      <div className="flex items-center gap-[9px] px-1 pt-0.5">
        <span className="grid size-6 shrink-0 place-items-center rounded-md bg-accent text-[10px] font-bold text-on-accent">
          LR
        </span>
        <div className="min-w-0">
          <p className="text-[13.5px] leading-tight font-semibold text-ink">Lei RAG</p>
          <p className="mt-px text-[10.5px] text-faint">Legislação federal</p>
        </div>
      </div>

      <button
        type="button"
        onClick={onNewConversation}
        disabled={!hasMessages && !streaming}
        className="focus-ring flex w-full items-center justify-center gap-1.5 rounded-[7px] bg-accent py-2 text-[12.5px] font-semibold text-on-accent transition-colors duration-150 hover:brightness-105 disabled:cursor-not-allowed disabled:opacity-40"
      >
        <PlusIcon className="size-[13px]" />
        Nova consulta
      </button>

      <section aria-label="Conversas">
        <p className="text-[10px] tracking-[0.13em] text-faint uppercase">Conversas</p>
        <p className="mt-1 text-[10.5px] text-faint">Salvas neste navegador.</p>
        <div aria-hidden="true" className="mt-2 h-24 rounded-lg border border-dashed border-line-strong" />
      </section>

      <div className="mt-auto">
        <LawList
          laws={laws}
          selected={selected}
          status={lawsStatus}
          onToggle={onToggleLaw}
          onRetry={onRetryLaws}
        />
      </div>
    </div>
  )
}
