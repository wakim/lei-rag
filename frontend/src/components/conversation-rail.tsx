import type { StoredConversation } from '../lib/conversations'
import type { LawFilterStatus, LawSummary } from '../lib/laws'
import { PlusIcon, TrashIcon } from './icons'
import { LawList } from './law-list'

interface ConversationRailProps {
  conversations: StoredConversation[]
  activeId: string
  hasMessages: boolean
  streaming: boolean
  laws: LawSummary[]
  selected: ReadonlySet<string>
  lawsStatus: LawFilterStatus
  onNewConversation: () => void
  onToggleLaw: (slug: string) => void
  onRetryLaws: () => void
  onOpenConversation: (id: string) => void
  onDeleteConversation: (id: string) => void
  // Only the drawer instance passes onClose; it renders the close button.
  onClose?: () => void
}

// ConversationRail is the left column of the workspace: brand, "Nova
// consulta", the conversations saved in this browser (PLAN 10.7, store from
// task 9.8) and the law list. It is rendered twice (desktop column + mobile
// <dialog> drawer), so it must not use DOM ids.
export function ConversationRail({
  conversations,
  activeId,
  hasMessages,
  streaming,
  laws,
  selected,
  lawsStatus,
  onNewConversation,
  onToggleLaw,
  onRetryLaws,
  onOpenConversation,
  onDeleteConversation,
  onClose,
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
        {onClose ? (
          <button
            type="button"
            onClick={onClose}
            aria-label="Fechar painel"
            title="Fechar painel"
            className="focus-ring ml-auto rounded-md px-2 py-1 text-[12px] font-medium text-muted transition-colors duration-150 hover:bg-surface/60 hover:text-ink"
          >
            Fechar
          </button>
        ) : null}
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
        {conversations.length === 0 ? (
          <p className="mt-2 text-[12px] text-muted">Nenhuma conversa salva ainda.</p>
        ) : (
          <ul className="mt-[7px] flex flex-col gap-0.5">
            {conversations.map((conversation) => {
              const active = conversation.id === activeId
              const deleteLabel = `Excluir a conversa "${conversation.title}"`
              return (
                <li
                  key={conversation.id}
                  className={`group flex items-center rounded-md border transition-colors duration-150 ${
                    active
                      ? 'border-line-strong bg-surface text-ink shadow-(--shadow-1)'
                      : 'border-transparent text-muted hover:bg-surface/60 hover:text-ink'
                  }`}
                >
                  <button
                    type="button"
                    onClick={() => onOpenConversation(conversation.id)}
                    disabled={streaming || active}
                    aria-current={active ? 'true' : undefined}
                    title={conversation.title}
                    className={`focus-ring min-w-0 flex-1 truncate rounded-md py-[7px] pr-1 pl-[9px] text-left text-[12.5px] leading-[1.35] disabled:cursor-default ${
                      active ? 'font-medium' : 'disabled:opacity-60'
                    }`}
                  >
                    {conversation.title}
                  </button>
                  <button
                    type="button"
                    onClick={() => onDeleteConversation(conversation.id)}
                    disabled={streaming}
                    aria-label={deleteLabel}
                    title={deleteLabel}
                    className="focus-ring mr-1 grid size-6 shrink-0 place-items-center rounded-md text-faint opacity-0 transition-colors duration-150 group-focus-within:opacity-100 group-hover:opacity-100 hover:text-danger disabled:cursor-not-allowed disabled:opacity-40 max-[879px]:opacity-100 pointer-coarse:opacity-100"
                  >
                    <TrashIcon className="size-[13px]" />
                  </button>
                </li>
              )
            })}
          </ul>
        )}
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
