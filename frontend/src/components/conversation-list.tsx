import type { StoredConversation } from '../lib/conversations'

interface ConversationListProps {
  conversations: StoredConversation[]
  activeId: string
  disabled: boolean
  onOpen: (id: string) => void
  onDelete: (id: string) => void
}

const dateFormat = new Intl.DateTimeFormat('pt-BR', { dateStyle: 'short', timeStyle: 'short' })

// ConversationList shows the conversations saved in this browser (task 9.8).
export function ConversationList({
  conversations,
  activeId,
  disabled,
  onOpen,
  onDelete,
}: ConversationListProps) {
  return (
    <section aria-label="Conversas salvas" className="border-b border-stone-200 bg-white">
      <div className="mx-auto w-full max-w-3xl px-4 py-3">
        <p className="mb-2 text-xs text-stone-600">
          Conversas salvas neste navegador. Nada é guardado no servidor.
        </p>
        {conversations.length === 0 ? (
          <p className="text-sm text-stone-600">Nenhuma conversa salva ainda.</p>
        ) : (
          <ul className="max-h-64 divide-y divide-stone-100 overflow-y-auto">
            {conversations.map((conversation) => {
              const active = conversation.id === activeId
              return (
                <li key={conversation.id} className="flex items-center gap-3 py-2">
                  <button
                    type="button"
                    onClick={() => onOpen(conversation.id)}
                    disabled={disabled || active}
                    aria-current={active ? 'true' : undefined}
                    className="min-w-0 flex-1 text-left disabled:cursor-default"
                  >
                    <span
                      className={`block truncate text-sm ${active ? 'font-semibold text-stone-900' : 'text-stone-800 hover:underline'}`}
                    >
                      {conversation.title}
                    </span>
                    <span className="block text-xs text-stone-600">
                      {dateFormat.format(conversation.updatedAt)}
                      {active ? ' · conversa atual' : ''}
                    </span>
                  </button>
                  <button
                    type="button"
                    onClick={() => onDelete(conversation.id)}
                    disabled={disabled}
                    aria-label={`Excluir a conversa "${conversation.title}"`}
                    className="shrink-0 rounded-md px-2 py-1 text-xs font-medium text-red-800 hover:bg-red-50 disabled:cursor-not-allowed disabled:opacity-40"
                  >
                    Excluir
                  </button>
                </li>
              )
            })}
          </ul>
        )}
      </div>
    </section>
  )
}
