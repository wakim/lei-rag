import type { FormEvent, KeyboardEvent, RefObject } from 'react'

import type { LawSummary } from '../lib/laws'
import { ArrowUpIcon, StopIcon } from './icons'

interface ComposerProps {
  value: string
  streaming: boolean
  laws: LawSummary[]
  selectedCount: number
  textareaRef: RefObject<HTMLTextAreaElement | null>
  onChange: (value: string) => void
  onStop: () => void
  onSubmit: (event: FormEvent<HTMLFormElement>) => void
  onKeyDown: (event: KeyboardEvent<HTMLTextAreaElement>) => void
}

// Composer is the question box at the bottom of the center column. Enter and
// Shift+Enter handling and the textarea auto-grow stay in the page (onKeyDown
// and the effect on `input`); the action button sends, or stops while
// streaming.
export function Composer({
  value,
  streaming,
  laws,
  selectedCount,
  textareaRef,
  onChange,
  onStop,
  onSubmit,
  onKeyDown,
}: ComposerProps) {
  return (
    <div className="composer-fade shrink-0 px-[26px] pt-2 pb-4">
      <div className="mx-auto w-full max-w-[720px]">
        <div className="mb-[7px] flex items-center justify-between gap-3 text-[10.5px] text-faint">
          {laws.length > 0 ? (
            <span>
              Escopo:{' '}
              <b className="font-semibold text-muted">
                {selectedCount} de {laws.length} leis
              </b>
            </span>
          ) : null}
          <span className="ml-auto max-[639px]:hidden">Enter envia · Shift+Enter quebra linha</span>
        </div>
        <form
          onSubmit={onSubmit}
          className="flex items-end gap-2.5 rounded-[10px] border border-line-strong bg-surface p-2 pl-3 transition-colors duration-150 focus-within:border-accent"
          style={{ boxShadow: 'var(--shadow-2)' }}
        >
          <textarea
            ref={textareaRef}
            value={value}
            onChange={(event) => onChange(event.target.value)}
            onKeyDown={onKeyDown}
            rows={1}
            aria-label="Sua pergunta"
            placeholder="Pergunte sobre as leis…"
            className="max-h-40 min-h-11 flex-1 resize-none border-0 bg-transparent px-0 py-1 text-[13.5px] leading-6 text-ink outline-none placeholder:text-faint"
          />
          {streaming ? (
            <button
              type="button"
              onClick={onStop}
              aria-label="Parar resposta"
              title="Parar"
              className="focus-ring grid size-8 shrink-0 place-items-center rounded-[7px] bg-accent text-on-accent transition-colors duration-150 hover:brightness-105"
            >
              <StopIcon className="size-[15px]" />
            </button>
          ) : (
            <button
              type="submit"
              disabled={!value.trim()}
              aria-label="Enviar"
              title="Enviar"
              className="focus-ring grid size-8 shrink-0 place-items-center rounded-[7px] bg-accent text-on-accent transition-colors duration-150 hover:brightness-105 disabled:cursor-not-allowed disabled:opacity-40"
            >
              <ArrowUpIcon className="size-[15px]" />
            </button>
          )}
        </form>
        <p className="mt-2 text-center text-[10.5px] text-faint">
          Respostas informativas; não substituem orientação jurídica.
        </p>
      </div>
    </div>
  )
}
