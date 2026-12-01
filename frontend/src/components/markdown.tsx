import type { ReactNode } from 'react'
import Markdown from 'react-markdown'
import type { Components } from 'react-markdown'

function buildComponents(onCitationClick?: (n: number) => void): Components {
  return {
    p: ({ children }) => <p className="mb-3 leading-relaxed last:mb-0">{children}</p>,
    strong: ({ children }) => <strong className="font-semibold text-ink">{children}</strong>,
    em: ({ children }) => <em className="italic">{children}</em>,
    ul: ({ children }) => (
      <ul className="mb-3 list-disc space-y-1 pl-5 last:mb-0">{children}</ul>
    ),
    ol: ({ children }) => (
      <ol className="mb-3 list-decimal space-y-1 pl-5 last:mb-0">{children}</ol>
    ),
    li: ({ children }) => <li className="pl-0.5">{children}</li>,
    blockquote: ({ children }) => (
      <blockquote className="mb-3 border-l-2 border-line-strong pl-3 text-muted last:mb-0">
        {children}
      </blockquote>
    ),
    a: ({ href, children }) => {
      const citation = citationNumber(href)
      if (citation !== null && onCitationClick) {
        return (
          <button
            type="button"
            onClick={() => onCitationClick(citation)}
            className="focus-ring mx-px inline-flex items-baseline gap-1 rounded-[4px] border border-accent/20 bg-accent-soft px-1.5 py-px align-baseline text-[11.5px] font-semibold leading-[1.5] text-accent-ink transition-colors duration-150 hover:border-accent"
          >
            {citationLabel(children)}
          </button>
        )
      }
      return (
        <a
          href={href}
          target="_blank"
          rel="noreferrer"
          className="font-medium text-accent underline underline-offset-2 hover:text-ink"
        >
          {children}
        </a>
      )
    },
    code: ({ children }) => (
      <code className="rounded bg-accent-soft/60 px-1 py-0.5 font-mono text-[0.9em]">
        {children}
      </code>
    ),
    pre: ({ children }) => (
      // A fixed dark code block in both themes (plan §4.12): it reads as code.
      <pre className="mb-3 overflow-x-auto rounded-lg bg-[#10161b] p-3 text-sm text-[#e6ebf0] last:mb-0 [&>code]:bg-transparent [&>code]:p-0 [&>code]:text-inherit">
        {children}
      </pre>
    ),
    h1: ({ children }) => (
      <h3 className="mb-2 mt-4 font-serif text-lg font-semibold text-ink first:mt-0">
        {children}
      </h3>
    ),
    h2: ({ children }) => (
      <h4 className="mb-2 mt-4 font-serif text-base font-semibold text-ink first:mt-0">
        {children}
      </h4>
    ),
    h3: ({ children }) => (
      <h5 className="mb-1 mt-3 font-semibold text-ink first:mt-0">{children}</h5>
    ),
    hr: () => <hr className="my-4 border-line" />,
  }
}

function citationNumber(href: string | undefined): number | null {
  if (!href?.startsWith('#fonte-')) {
    return null
  }
  const number = Number(href.slice('#fonte-'.length))
  return Number.isInteger(number) && number > 0 ? number : null
}

// The chip shows the citation without its surrounding brackets.
function citationLabel(children: ReactNode): string {
  const trimmed = toText(children).trim()
  return trimmed.startsWith('[') && trimmed.endsWith(']') ? trimmed.slice(1, -1).trim() : trimmed
}

// Flattens react-markdown's children (string, number, array or element) to plain text.
function toText(node: ReactNode): string {
  if (node == null || typeof node === 'boolean') return ''
  if (typeof node === 'string' || typeof node === 'number') return String(node)
  if (Array.isArray(node)) return node.map(toText).join('')
  if (typeof node === 'object' && 'props' in node) {
    return toText((node as { props: { children?: ReactNode } }).props.children)
  }
  return ''
}

export interface MarkdownTextProps {
  text: string
  onCitationClick?: (n: number) => void
}

export function MarkdownText({ text, onCitationClick }: MarkdownTextProps) {
  return <Markdown components={buildComponents(onCitationClick)}>{text}</Markdown>
}
