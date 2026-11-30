# Lei RAG frontend

TanStack Start (React + TypeScript + Tailwind CSS) app for the Lei RAG assistant.

## Setup

```bash
npm install
cp .env.example .env
npm run dev
```

The dev server listens on `http://localhost:3000`. `VITE_API_URL` points at the Go API
(`http://localhost:8080` by default) and is bundled into the client, so it must not contain secrets.

## Checks

```bash
npm run build
npx tsc --noEmit
```

Implementation plan: [`../docs/PLAN.md`](../docs/PLAN.md).
