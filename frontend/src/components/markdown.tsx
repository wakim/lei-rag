import Markdown from 'react-markdown'
import type { Components } from 'react-markdown'

function buildComponents(onCitationClick?: (n: number) => void): Components {
  return {
    p: ({ children }) => <p className="mb-3 leading-relaxed last:mb-0">{children}</p>,
    strong: ({ children }) => (
      <strong className="font-semibold text-stone-900">{children}</strong>
    ),
    em: ({ children }) => <em className="italic">{children}</em>,
    ul: ({ children }) => (
      <ul className="mb-3 list-disc space-y-1 pl-5 last:mb-0">{children}</ul>
    ),
    ol: ({ children }) => (
      <ol className="mb-3 list-decimal space-y-1 pl-5 last:mb-0">{children}</ol>
    ),
    li: ({ children }) => <li className="pl-0.5">{children}</li>,
    blockquote: ({ children }) => (
      <blockquote className="mb-3 border-l-2 border-stone-300 pl-3 text-stone-600 last:mb-0">
        {children}
      </blockquote>
    ),
    a: ({ href, children }) => {
      const citation = citationNumber(href)
      if (citation !== null && onCitationClick) {
        return (
          <a
            href={href}
            onClick={(event) => {
              event.preventDefault()
              onCitationClick(citation)
            }}
            className="cursor-pointer font-medium text-emerald-800 underline decoration-emerald-300 underline-offset-2 hover:text-emerald-950"
          >
            {children}
          </a>
        )
      }
      return (
        <a
          href={href}
          target="_blank"
          rel="noreferrer"
          className="font-medium text-emerald-800 underline underline-offset-2 hover:text-emerald-950"
        >
          {children}
        </a>
      )
    },
    code: ({ children }) => (
      <code className="rounded bg-stone-100 px-1 py-0.5 font-mono text-[0.9em]">{children}</code>
    ),
    pre: ({ children }) => (
      <pre className="mb-3 overflow-x-auto rounded-lg bg-stone-900 p-3 text-sm text-stone-100 last:mb-0 [&>code]:bg-transparent [&>code]:p-0 [&>code]:text-inherit">
        {children}
      </pre>
    ),
    h1: ({ children }) => (
      <h3 className="mb-2 mt-4 font-serif text-lg font-semibold text-stone-900 first:mt-0">
        {children}
      </h3>
    ),
    h2: ({ children }) => (
      <h4 className="mb-2 mt-4 font-serif text-base font-semibold text-stone-900 first:mt-0">
        {children}
      </h4>
    ),
    h3: ({ children }) => (
      <h5 className="mb-1 mt-3 font-semibold text-stone-900 first:mt-0">{children}</h5>
    ),
    hr: () => <hr className="my-4 border-stone-200" />,
  }
}

function citationNumber(href: string | undefined): number | null {
  if (!href?.startsWith('#fonte-')) {
    return null
  }
  const number = Number(href.slice('#fonte-'.length))
  return Number.isInteger(number) && number > 0 ? number : null
}

interface MarkdownTextProps {
  text: string
  onCitationClick?: (n: number) => void
}

export function MarkdownText({ text, onCitationClick }: MarkdownTextProps) {
  return <Markdown components={buildComponents(onCitationClick)}>{text}</Markdown>
}
