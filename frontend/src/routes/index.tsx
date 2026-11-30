import { createFileRoute } from '@tanstack/react-router'

export const Route = createFileRoute('/')({ component: Home })

function Home() {
  return (
    <main className="mx-auto flex min-h-screen max-w-2xl flex-col justify-center gap-3 p-8">
      <h1 className="text-3xl font-semibold">Lei RAG</h1>
      <p className="text-lg text-neutral-600">
        Assistente para consultar leis federais brasileiras.
      </p>
      <p className="text-sm text-neutral-500">Frontend em construção.</p>
    </main>
  )
}
