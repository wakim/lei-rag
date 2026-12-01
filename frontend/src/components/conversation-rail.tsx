import { PlusIcon } from './icons'

interface ConversationRailProps {
  hasMessages: boolean
  streaming: boolean
  onNewConversation: () => void
}

// ConversationRail is the left column of the workspace. The conversation list
// and the law list move in here in later tasks (PLAN 10.3 and 10.7); until
// then their sections are placeholders. The rail is rendered twice later
// (desktop + drawer), so it must not use DOM ids.
export function ConversationRail({
  hasMessages,
  streaming,
  onNewConversation,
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

      <section aria-label="Leis" className="mt-auto">
        <p className="text-[10px] tracking-[0.13em] text-faint uppercase">Leis</p>
        <div aria-hidden="true" className="mt-2 h-40 rounded-lg border border-dashed border-line-strong" />
      </section>
    </div>
  )
}
