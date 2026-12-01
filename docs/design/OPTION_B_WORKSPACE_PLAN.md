# Workspace UI (Option B) — implementation plan

Status: **in progress** — W0 done 2026-11-30, see §1.4 (overrides the persistence parts below)
Target: `frontend/` (TanStack Start, React 19, Tailwind CSS 4)
Reference design: [`chat-options.html`](./chat-options.html) — open it and select **B · Workspace**
Author: design exploration session, 2026-11-30
Execution model: one task per turn, one commit per task (see `AGENTS.md` → Workflow)

---

## 0. How to use this document

This plan is written for agents with limited context and no design judgement. Follow it literally.

1. Read this whole document, then `AGENTS.md`, then `docs/PLAN.md` §8, §9 and §13.
2. Read every file listed in §3 before editing it.
3. Do **one** task from §13 per turn. Do not bundle tasks, do not add "while I'm here" features.
4. When something here contradicts the code, **stop and ask** — do not improvise.
5. Do not add dependencies, tests, fixtures, mocks or backend changes. None are needed.
6. Run the **W0 pre-flight audit** (§13) before writing any persistence code. If a conversation store
   already exists, stop and update this plan before proceeding.
7. Verify with the commands in §14 and paste the real output in the final report.
8. Update `docs/PLAN.md` and `docs/BACKLOG.md` as described in §15 in the same commit as the task
   that changes behavior.

Inside code snippets, `…` means "the existing props/handlers go here". Never paste a literal `…` into
code.

The HTML mock is a **visual reference only**. Do not copy its sample answers, fake conversation list,
fake law counts, "Compartilhar" button or "Em resumo" callout into the app. All data must come from
the real API and from state produced by real user actions.

---

## 1. Why this change

The current frontend works but is a single centered column: the law filter is a cramped checkbox row
above the composer, every source is expanded inside the message bubble, and there is no dark theme.

Option **B (Workspace)** was chosen by the user. It turns the page into a three-column working
environment:

- **Left rail** — brand, "Nova consulta", conversation list (persisted locally), and the law filter as
  a vertical checklist with chunk counts.
- **Center** — the conversation: sticky header, compact message bubbles, inline citation chips,
  composer with scope summary.
- **Right inspector** — the active source (law, article, path, similarity, full excerpt, Planalto
  link) plus the other sources of the same answer.

Plus a **light/dark theme toggle** that persists across reloads and follows the OS on first visit, and
conversations kept so a reload does not lose work — using an existing conversation store if the W0
audit finds one, and `localStorage` otherwise (D1).

### 1.1 Goals

- Visual parity with option B in `chat-options.html` at desktop widths.
- Keep every existing behavior: SSE streaming, stop, new conversation, follow-up condensing,
  citations linking to sources, law filtering, disclaimer.
- Theme toggle (light/dark) with no flash on load and no hydration errors.
- Conversations and their sources restored after reload from the conversation store chosen in D1:
  an existing store if the pre-flight audit finds one, `localStorage` otherwise.
- Responsive: 3 columns → 2 columns → single column with a drawer.
- Accessible: keyboard reachable, focus visible, labelled controls, AA contrast.

### 1.2 Non-goals

- No backend changes. If a conversation store **already exists**, use it as-is (D1); do not modify its
  schema, routes or behavior.
- No **new** server-side persistence and no database changes. The pre-flight audit (W0) decides between
  an existing conversation store and `localStorage`; never add both. This deliberately changes the
  PLAN §9 sentence "Conversation state lives in React state only (no persistence in v1)" — update that
  sentence in the same phase with whichever store is chosen. The later "server-side conversation
  storage" item in PLAN §13 stays untouched unless W0 finds it already implemented.
- No new npm dependency (icons are inline SVG; no icon package, no component library, no router change).
- No new route. `src/routeTree.gen.ts` must not change.
- No rename or restyle of the Go API.
- No automated tests of any kind.

### 1.3 Decisions (approved 2026-11-30)

All five decisions below are final for this phase. Do not re-open them; if something contradicts the
code, stop and ask.

| # | Decision | Chosen behavior |
|---|---|---|
| D1 | Conversation history storage | **Decide at execution time (W0).** Audit the repo/API for an existing conversation store. If one exists and works, use it and do **not** add `localStorage`. If none exists, use `localStorage` as specified in §4.4. Never build both. |
| D2 | `chunk_count` numbers next to laws | Shown, with tooltip/aria-label "N trechos indexados". Never call them articles. |
| D3 | Retrieval score | Shown only when `score > 0`, as "similaridade 0,842". `score === 0` renders "busca textual". |
| D4 | Date grouping in the rail | Not used. The rail label is "Conversas" (no "Hoje"/"Ontem", no timestamps). |
| D5 | Mobile law filter | Inside the same drawer as the conversation list. |

D1 is a **gate**, not a preset. W0 must produce evidence (commands + output) before any persistence code
is written. Definitions:

- **Existing conversation store** means at least: a real persistence mechanism for conversations or
  messages (DB tables + queries, or an equivalent service) **and** a documented way for the frontend to
  read/write it (HTTP endpoints, or an already-used client module in this repo). Stale tables with no
  endpoints, a PLAN bullet, or a TODO do **not** count.
- If W0 finds a complete, working store: **stop**, update this plan (state shape, load/save flow and
  §4.4/§4.16) and `docs/PLAN.md` §9 to the real contract, then implement against it. Do not invent an
  API and do not build a `localStorage` copy.
- If W0 finds a partial store (tables but no endpoints, endpoints but no tables, undocumented contract):
  **stop and ask the user**. Building the missing half is backend work outside this plan.
- If W0 finds nothing: use `localStorage`. It becomes the v1 store, and `lib/conversations.ts` is the
  only module that touches it. If server-side storage is added later, replace the load/save functions
  there and keep the rest of the UI unchanged.

### 1.4 W0 result and plan amendments (2026-11-30) — read before §3–§16

The W0 audit (§13) ran on branch `phase-10/workspace-ui`. Evidence is in `docs/BACKLOG.md` (Phase 10,
row P10.0). Result: **an existing client-side store already used by the app** — task 9.8
(`frontend/src/lib/conversations.ts` + `components/conversation-list.tsx`, PLAN §9) and the rolling
summary of task 9.9. No server tables or endpoints exist. Per D1 the existing store is used **as-is**.
This section overrides every conflicting sentence below; where §3.2, §4.4, §4.9, §4.16, §13 W7 or
Appendix E disagree with it, this section wins.

**A1 — Phase numbering.** PLAN §13 already has Phase 9 (9.1–9.12, all done). This work is registered as
**Phase 10 — Workspace UI**, tasks **10.1–10.8** (= W1–W8). Branch `phase-10/workspace-ui`. BACKLOG
rows are `P10.1`…`P10.8`.

**A2 — Store contract (do not change `lib/conversations.ts` semantics).** The real module exports
`StoredConversation { id, title, updatedAt, messages, summary?, summarizedCount? }`,
`conversationTitle(messages)`, `loadConversations()`, `saveConversation(c)` (upsert, newest first,
cap 50, drops oldest on quota), `deleteConversation(id)`, `loadActiveId()`, `saveActiveId(id)` and
`restoreMessages(messages)`. Keys: `lei-rag:conversations:v1` and `lei-rag:active-conversation:v1`.
Do **not** create `loadWorkspace`/`saveWorkspace`, the `leirag-workspace` key, `Conversation`,
`archiveConversation`, `newConversation`, `titleFromQuestion` or `MAX_STORED_MESSAGES`. Appendix E is
void. The theme key `leirag-theme` (§4.2) is unaffected.

**A3 — Page state (replaces the persistence parts of §3.2 and §4.16).** Keep the existing `Home` state
and effects verbatim: `conversations: StoredConversation[]`, `hydrated`, `dirtyRef`, `summary`,
`summarizedCount`, the load-after-mount effect, the save effect (only after a sent question, never
while streaming), `openStored`, `handleOpenConversation`, `handleDeleteConversation`,
`handleNewConversation`, and the `history_summary`/`summarized_messages` handling in `handleSend`.
There is no `archive` and no `title` state: the header title is derived —
`messages.length > 0 ? conversationTitle(messages) : 'Nova consulta'`. Add only what the design
needs: `activeSource` (reset to `null` in `openStored`/`handleNewConversation`/delete-of-active), the
dialog ref, and the theme. `showConversations` and the "Conversas (N)" toggle go away in W7 (the rail
replaces them).

**A4 — Rail (replaces §4.9 props/item 3).**

```ts
interface ConversationRailProps {
  conversations: StoredConversation[]   // newest first, from state
  activeId: string
  hasMessages: boolean
  streaming: boolean
  laws: LawSummary[]
  selected: ReadonlySet<string>
  lawsStatus: LawFilterStatus
  onNewConversation: () => void
  onOpenConversation: (id: string) => void
  onDeleteConversation: (id: string) => void
  onToggleLaw: (slug: string) => void
  onRetryLaws: () => void
  onClose?: () => void
}
```

- "Conversas" section is always shown. Items are `conversations` in order; the item whose `id ===
  activeId` gets `aria-current="true"` and the surface background/border and is not clickable to open.
  If the active conversation has messages but is not in the list yet, nothing extra is rendered (it is
  saved after the first answer starts).
- Each item has a delete icon button (`TrashIcon` or `XIcon` from `icons.tsx`),
  `aria-label="Excluir a conversa \"{title}\""`, `title` same text, visible on hover/focus-within of
  the row and always visible on touch widths. Deleting keeps the existing behavior (deleting the
  active one starts a new conversation). Open/delete are disabled while streaming.
- No timestamps (D4). Empty list string: `Nenhuma conversa salva ainda.` Under the label, one faint
  line: `Salvas neste navegador.`
- `conversation-list.tsx` is deleted in W7 once the rail renders the list.

**A5 — API contract addition (§2.1).** Since task 9.9, `/api/ask` also accepts optional
`history_summary`, and the `meta` event may carry `history_summary` and `summarized_messages`. Keep
that code path untouched.

**A6 — Current sizes (§2).** `routes/index.tsx` is 414 lines, `lib/chat.ts` 41 (adds
`historyWindow`), `lib/conversations.ts` 130 and is **not** new; `components/conversation-list.tsx` (69)
exists.

**A7 — W7 Verify (replaces the storage checks).** Two conversations, switch back and forth, continue
each: each keeps its own history and `conversation_id`. Reload restores the active one (via
`lei-rag:active-conversation:v1`) and the list. Inspect `localStorage["lei-rag:conversations:v1"]`:
array, newest first, no `streaming` field. Delete inactive/active behave as in P9.8. Drawer checks are
unchanged.

**A8 — Strings.** `Rail empty` becomes `Nenhuma conversa salva ainda.`; add `Salvas neste navegador.`
and `Excluir a conversa "{title}"`.

---

## 2. Current state (read these files first)

All paths relative to the repository root.

| File | Lines | What it does today | What happens to it |
|---|---|---|---|
| `frontend/src/routes/index.tsx` | 302 | Page component: all chat state, send/stop/new conversation, layout, empty state | **Rewritten**; becomes orchestration + shell |
| `frontend/src/routes/__root.tsx` | 41 | HTML shell, head meta, stylesheet link | **Edited**: add theme init script |
| `frontend/src/styles.css` | 15 | Imports Tailwind, box-sizing, body margin | **Rewritten**: tokens, base, structural classes |
| `frontend/src/components/chat-message.tsx` | 121 | User/assistant bubble, citation click, sources panel | **Rewritten/adapted** for the new bubble and lifted active source |
| `frontend/src/components/law-filter.tsx` | 65 | Horizontal checkbox row above composer | **Rewritten** as `LawList` (vertical, counts, locked last law) |
| `frontend/src/components/markdown.tsx` | 90 | react-markdown components; citation links are green anchors | **Edited**: citation link renders as a chip |
| `frontend/src/components/sources-panel.tsx` | 92 | Inline collapsible source list inside the bubble | **Adapted**: tokens, controlled `active`, used inline below 1120 px |
| `frontend/src/lib/ask.ts` | 290 | SSE client (`ask`, `AskError`) | **Untouched** |
| `frontend/src/lib/chat.ts` | 28 | `ChatMessage`, `historyFrom` | **Untouched** |
| `frontend/src/lib/laws.ts` | 61 | `fetchLaws`, `lawFilterPayload`, `LawSummary` | **Untouched** |
| `frontend/src/lib/citations.ts` | 54 | Indexes sources and rewrites `[CDC, art. 49]` to `#fonte-N` links | **Untouched** |
| `frontend/src/lib/lawref.ts` | — | Article normalization shared with the backend | **Untouched** |
| `frontend/package.json` | 37 | Scripts `dev`, `build`; deps pinned | **Untouched** |
| `frontend/.env.example` | 1 | `VITE_API_URL=http://localhost:8080` | **Untouched** |

New files to create (see §4):

```
frontend/src/lib/theme.ts
frontend/src/lib/conversations.ts
frontend/src/lib/format.ts
frontend/src/components/icons.tsx
frontend/src/components/theme-toggle.tsx
frontend/src/components/conversation-rail.tsx
frontend/src/components/law-list.tsx
frontend/src/components/chat-thread.tsx
frontend/src/components/composer.tsx
frontend/src/components/source-inspector.tsx
```

### 2.1 API contract you must not change

`POST /api/ask` request (only `conversation_id`, `question`, `history`, `laws`):

```json
{
  "conversation_id": "7f3c2a9e-…",
  "question": "E se eu comprei na loja física?",
  "history": [{ "role": "user", "content": "…" }, { "role": "assistant", "content": "…" }],
  "laws": ["cdc"]
}
```

SSE events: `meta` (`standalone_question`), `sources` (array), `token` (`{ text }`), `done`
(`{ usage, latency_ms, not_found, invalid_citations? }`), `error` (`{ message }`).

`GET /api/laws` returns:

```json
{ "laws": [ { "slug": "cdc", "short_name": "CDC", "title": "Código de Defesa do Consumidor", "chunk_count": 412 } ] }
```

Source object (exactly these seven fields):

```ts
interface AskSource {
  n: number
  law: string      // "CDC"
  article: string  // "Art. 49"
  path: string     // "LIVRO I …"
  url: string      // Planalto source_url, may be ""
  score: number    // cosine similarity; 0 means FTS-only or direct article lookup
  content: string  // the article excerpt, plain text with newlines
}
```

`score === 0` is meaningful, not missing data (PLAN §8). Never hide a source because of it.

### 2.2 Existing behaviors that must survive verbatim

- `historyFrom(messages)` builds `history[]` (last 20 messages, 4000 chars each).
- `lawFilterPayload(laws, selected)` returns `[]` when everything is selected, the selected slugs
  otherwise. Keep this function and its call site.
- The last checked law cannot be unchecked (the UI prevents an empty selection).
- Streaming: `patchMessage(id, update)` appends tokens; `AbortController` in `abortRef`; stop keeps the
  partial answer and marks `stopped: true`.
- Auto-scroll only while the user is within 80 px of the bottom (`stickToBottomRef`).
- Textarea auto-grows up to 160 px.
- Enter sends, Shift+Enter inserts a newline, IME composition is respected.
- Follow-up answers show `Busca: {standalone_question}`.
- On error: `AskError.message` inside the message; keep "Não foi possível obter a resposta." fallback.

---

## 3. Target architecture

### 3.1 Component tree

```
Home (routes/index.tsx)                     ← owns all state and handlers
├─ WorkspaceShell (plain div in Home)       ← grid .workspace-grid, h-dvh, overflow hidden
│  ├─ ConversationRail (aside, desktop)     ← brand, Nova consulta, conversas, LawList
│  ├─ <main> (center column)
│  │  ├─ ChatHeader                        ← title, subtitle, scope, ThemeToggle
│  │  ├─ ChatThread                        ← scroll container, EmptyState, messages
│  │  │  └─ ChatMessageView × n
│  │  │     ├─ UserMessage
│  │  │     └─ AssistantMessage
│  │  │        ├─ MarkdownText (citation chips)
│  │  │        └─ SourcesPanel variant="inline"
│  │  ├─ Composer                          ← textarea + send/stop + meta row
│  │  └─ footer disclaimer
│  └─ SourceInspector (aside, desktop)     ← active source + other sources
├─ railDialog (<dialog>)                   ← ConversationRail again for < 880 px
└─ ThemeToggle is rendered once inside ChatHeader
```

`<dialog>` is native, closed by default, and is not part of the desktop grid. Rendering the rail twice
is intentional; the rail must not use DOM `id`s so duplication is safe.

### 3.2 State ownership

All state stays in `Home` (same as today). No context, no store, no reducer library.

```ts
// conversation (hydrated once from the store chosen in W0, then persisted — see §4.4/§4.16)
const [messages, setMessages] = useState<ChatMessage[]>([])
const [conversationId, setConversationId] = useState(() => crypto.randomUUID())
const [title, setTitle] = useState('Nova consulta')
const [archive, setArchive] = useState<Conversation[]>([])      // finished conversations, newest first
const [hydrated, setHydrated] = useState(false)                 // store load finished

// laws (unchanged from today)
const [laws, setLaws] = useState<LawSummary[]>([])
const [selectedLaws, setSelectedLaws] = useState<Set<string>>(() => new Set())
const [lawsStatus, setLawsStatus] = useState<LawFilterStatus>('loading')

// streaming (unchanged from today)
const [input, setInput] = useState('')
const [streaming, setStreaming] = useState(false)
const abortRef = useRef<AbortController | null>(null)
const stickToBottomRef = useRef(true)
const scrollRef = useRef<HTMLDivElement>(null)
const bottomRef = useRef<HTMLDivElement>(null)
const textareaRef = useRef<HTMLTextAreaElement>(null)

// selection
const [activeSource, setActiveSource] = useState<{ messageId: string; n: number } | null>(null)
```

`Conversation` (in `lib/conversations.ts`):

```ts
export interface Conversation {
  id: string          // the conversation_id sent to /api/ask
  title: string       // derived from the first question
  messages: ChatMessage[]
}
```

Rules:

- `activeSource` is reset to `null` whenever the active conversation changes.
- When a `sources` event arrives for the streaming assistant message and `activeSource` is `null`,
  auto-select `{ messageId: assistantId, n: sources[0].n }` so the inspector is not empty. Never
  override a selection the user already made.
- Archived conversations keep their own `id` and full `messages`; `historyFrom` keeps working when a
  conversation is reopened.
- `archive` is capped at 20 entries (drop the oldest).
- **Persistence (D1, decided by W0):**
  - **No existing store:** on mount, load `{ active, archive }` from `loadWorkspace()`; after
    `hydrated` is true and `streaming` is false, save the current `{ id, title, messages }` plus
    `archive` through `saveWorkspace()`. Never write while tokens are streaming. Details in §4.16.
  - **Existing store:** stop and update this plan before writing UI code. The state shape, loading
    (maybe async/HTTP) and saving flow must follow the real contract. Do not keep the `localStorage`
    effects as a second copy.

### 3.3 Data flow for citations

```
Markdown [CDC, art. 49]
  → citations.ts rewrites to [\[CDC, art. 49\]](#fonte-2)   (existing, untouched)
  → MarkdownText renders #fonte-2 as <button class="citation-chip">CDC art. 49</button>
  → onCitationClick(2)
  → AssistantMessage: opens its inline SourcesPanel + expands item 2
  → Home: setActiveSource({ messageId, n: 2 })
  → SourceInspector shows item 2 of that message's sources
```

On screens ≥ 1120 px the inline panel is hidden by CSS; the click still sets the inspector. On smaller
screens the inspector is hidden and the inline panel is what the user sees.

---

## 4. File-by-file specification

### 4.1 `frontend/src/styles.css` (rewrite)

Keep it small: tokens, base rules, a handful of structural classes. Everything else is Tailwind
utilities in components.

```css
@import "tailwindcss";

/* ---------- design tokens ---------- */
:root {
  --bg: #eef2f5;
  --surface: #ffffff;
  --rail: #f7f9fb;
  --ink: #16202a;
  --muted: #5c6c7a;
  --faint: #8fa0ae;
  --line: #e2e8ee;
  --line-strong: #d3dae1;
  --accent: #0f6e8c;
  --accent-soft: #e3f1f6;
  --accent-ink: #0a4c61;
  --on-accent: #ffffff;
  --danger: #b3261e;
  --shadow-1: 0 1px 2px rgb(16 32 42 / 0.04);
  --shadow-2: 0 2px 6px rgb(16 32 42 / 0.05);
  --shadow-3: 0 12px 32px -12px rgb(0 0 0 / 0.16);
  color-scheme: light;
}

[data-theme="dark"] {
  --bg: #0e1216;
  --surface: #151a1f;
  --rail: #11161b;
  --ink: #e6ebf0;
  --muted: #93a1ae;
  --faint: #6d7b88;
  --line: #222a32;
  --line-strong: #2b343d;
  --accent: #63c3da;
  --accent-soft: #16323a;
  --accent-ink: #a7dded;
  --on-accent: #10161b;
  --danger: #f2b8b5;
  --shadow-1: 0 1px 2px rgb(0 0 0 / 0.35);
  --shadow-2: 0 2px 8px rgb(0 0 0 / 0.4);
  --shadow-3: 0 16px 40px -16px rgb(0 0 0 / 0.7);
  color-scheme: dark;
}

@theme inline {
  --color-canvas: var(--bg);
  --color-surface: var(--surface);
  --color-rail: var(--rail);
  --color-ink: var(--ink);
  --color-muted: var(--muted);
  --color-faint: var(--faint);
  --color-line: var(--line);
  --color-line-strong: var(--line-strong);
  --color-accent: var(--accent);
  --color-accent-soft: var(--accent-soft);
  --color-accent-ink: var(--accent-ink);
  --color-on-accent: var(--on-accent);
  --color-danger: var(--danger);
}

/* ---------- base ---------- */
* { box-sizing: border-box; }
html, body, #app { height: 100%; }
body { margin: 0; background: var(--bg); color: var(--ink); }

.scroll-thin { scrollbar-width: thin; scrollbar-color: var(--line-strong) transparent; }
.focus-ring:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }

.composer-fade {
  background: linear-gradient(to top, var(--bg) 62%, transparent);
}

/* ---------- structural layout (kept as CSS so breakpoints are explicit) ---------- */
.workspace-grid {
  display: grid;
  grid-template-columns: 248px minmax(0, 1fr) 300px;
  min-height: 0;
  height: 100%;
}
@media (max-width: 1119px) {
  .workspace-grid { grid-template-columns: 232px minmax(0, 1fr); }
  .inspector { display: none; }
}
@media (max-width: 879px) {
  .workspace-grid { grid-template-columns: minmax(0, 1fr); }
  .rail-desktop { display: none; }
}
@media (min-width: 1120px) {
  .inline-sources { display: none; }
}

.rail-dialog {
  margin: 0;
  height: 100dvh;
  max-height: none;
  width: 86vw;
  max-width: 320px;
  padding: 0;
  border: 0;
  background: var(--rail);
  color: var(--ink);
}
.rail-dialog::backdrop { background: rgb(0 0 0 / 0.45); }

@media (prefers-reduced-motion: reduce) {
  *, *::before, *::after {
    transition-duration: 0.01ms !important;
    animation-duration: 0.01ms !important;
  }
}
```

Notes:

- Tailwind v4 maps `--color-*` tokens to utilities automatically: `bg-surface`, `text-muted`,
  `border-line`, `bg-accent`, `text-on-accent`, `bg-accent-soft`, `text-accent-ink`, `text-danger`.
  **Do not** use `stone-*`, `white`, `black`, `emerald-*` in the new components, except `transparent`.
- Do not use `dark:` variants in components. The tokens switch by themselves.
- `@theme inline` is required: it makes Tailwind emit `var(--bg)`-style colors instead of copying
  values. If utilities like `bg-canvas` are missing, this block is wrong. The syntax above is correct
  for Tailwind 4.3.5.

### 4.2 `frontend/src/lib/theme.ts` (new)

```ts
export type Theme = 'light' | 'dark'

export const THEME_STORAGE_KEY = 'leirag-theme'

// Inline in <head> before first paint. Keep this string in sync with applyTheme.
export const THEME_INIT_SCRIPT = `(function(){try{var t=localStorage.getItem('leirag-theme');if(t!=='light'&&t!=='dark'){t=window.matchMedia('(prefers-color-scheme: dark)').matches?'dark':'light';}document.documentElement.dataset.theme=t;}catch(e){document.documentElement.dataset.theme='light';}})();`

export function readStoredTheme(): Theme | null {
  try {
    const value = localStorage.getItem(THEME_STORAGE_KEY)
    return value === 'light' || value === 'dark' ? value : null
  } catch {
    return null
  }
}

export function systemTheme(): Theme {
  if (typeof window === 'undefined') return 'light'
  return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
}

export function currentTheme(): Theme {
  if (typeof document === 'undefined') return 'light'
  return document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light'
}

// persist=false is for OS-following updates that must not overwrite the user's future choice.
export function applyTheme(theme: Theme, persist = true): void {
  document.documentElement.dataset.theme = theme
  if (!persist) return
  try {
    localStorage.setItem(THEME_STORAGE_KEY, theme)
  } catch {
    // Private mode / storage disabled: the theme still applies for this page.
  }
}

export function toggleTheme(theme: Theme): Theme {
  return theme === 'dark' ? 'light' : 'dark'
}
```

Requirements:

- `currentTheme()` must be safe on the server: return `'light'` when `document` is undefined.
- On first visit (no stored value) the inline script selects the OS preference. After the user clicks,
  the choice is stored and wins.
- If no stored value exists, subscribe to `matchMedia('(prefers-color-scheme: dark)')` changes and
  update the theme live with `applyTheme(next, false)` so the OS preference is not persisted.
  Unsubscribe when the component unmounts or after the first explicit choice. Keep this listener inside
  `ThemeToggle` (not in module scope):

```ts
useEffect(() => {
  if (readStoredTheme()) return
  const query = window.matchMedia('(prefers-color-scheme: dark)')
  const onChange = () => {
    if (readStoredTheme()) return // an explicit choice now wins
    const next = systemTheme()
    applyTheme(next, false)
    setTheme(next)
  }
  query.addEventListener('change', onChange)
  return () => query.removeEventListener('change', onChange)
}, [])
```

- Never store the theme in React context; the DOM attribute is the source of truth.

### 4.3 `frontend/src/routes/__root.tsx` (edit)

Add the init script as the **first child of `<head>`**, before `<HeadContent />`:

```tsx
import { THEME_INIT_SCRIPT } from '../lib/theme'
// …
<head>
  <script dangerouslySetInnerHTML={{ __html: THEME_INIT_SCRIPT }} />
  <HeadContent />
</head>
```

Why: the script must run before the first paint to avoid a light flash in dark mode. It is a constant
string; no user data is interpolated. Do not use `useEffect` for this.

Optionally render `<html lang="pt-BR" suppressHydrationWarning>`; the inline script mutates
`data-theme` before React hydrates and React does not render that attribute, so a warning is unlikely.
Add `suppressHydrationWarning` only if a real hydration warning appears, and say so in the report.

### 4.4 `frontend/src/lib/conversations.ts` (new) — `localStorage` fallback

> **Precondition:** implement the `loadWorkspace`/`saveWorkspace` half of this section **only when W0
> finds no conversation store**. If W0 finds one, stop and replace this section with the real contract
> before coding. `titleFromQuestion`, `archiveConversation` and `newConversation` remain useful either
> way.

This module owns **all** `localStorage` access for conversations. No component may call
`localStorage` directly.

```ts
import type { ChatMessage } from './chat'
import type { AskSource } from './ask'

export interface Conversation {
  id: string          // the conversation_id sent to /api/ask
  title: string       // derived from the first question
  messages: ChatMessage[]
}

export interface WorkspaceStorage {
  version: 1
  active: Conversation
  archive: Conversation[]
}

export const WORKSPACE_STORAGE_KEY = 'leirag-workspace'
export const WORKSPACE_STORAGE_VERSION = 1
export const MAX_ARCHIVED_CONVERSATIONS = 20
export const MAX_STORED_MESSAGES = 60
export const NEW_CONVERSATION_TITLE = 'Nova consulta'
export const CONVERSATION_TITLE_MAX = 52

export function newConversation(id?: string): Conversation
export function titleFromQuestion(question: string): string
export function archiveConversation(
  list: Conversation[],
  conversation: Conversation,
): Conversation[]
export function loadWorkspace(): WorkspaceStorage | null
export function saveWorkspace(workspace: WorkspaceStorage): boolean
```

`newConversation` returns `{ id: id ?? crypto.randomUUID(), title: NEW_CONVERSATION_TITLE, messages: [] }`.

`titleFromQuestion`:

- trim, collapse all whitespace runs to one space;
- keep the trailing `?`/`!`;
- slice to `CONVERSATION_TITLE_MAX` and append `…` when truncated (one character);
- return `NEW_CONVERSATION_TITLE` when the input is empty.

`archiveConversation`:

- removes any entry with the same `id` (last write wins), puts the new one first, slices to
  `MAX_ARCHIVED_CONVERSATIONS`.
- Callers must not archive a conversation with zero messages.

`loadWorkspace` — defensive, must never throw:

1. `try { localStorage.getItem(WORKSPACE_STORAGE_KEY) }`, return `null` when absent, unreadable or
   storage is disabled.
2. `JSON.parse` inside the same `try`; return `null` on syntax errors.
3. Require `parsed.version === WORKSPACE_STORAGE_VERSION`. A different version means "ignore", not
   "migrate" (there is no migration in v1).
4. Validate `active` and every `archive[]` entry with a small `toConversation(value)` guard:
   - `id` is a non-empty string; `title` is a string (fallback to `NEW_CONVERSATION_TITLE`);
   - `messages` is an array; keep only items where `id` is a string, `role` is `'user' | 'assistant'`
     and `content` is a string;
   - `sources`, when present, must be an array; filter to entries with numeric `n`, numeric `score` and
     string `law`/`article`/`path`/`url`/`content`, keeping the valid ones (missing or non-array →
     no `sources` field);
   - optional `standaloneQuestion`/`error` strings, `isFollowUp`/`stopped` booleans (drop wrong types);
   - keep only the last `MAX_STORED_MESSAGES` messages;
   - drop the conversation entirely when `id` is invalid.
5. If `active` is invalid, return `null`. Filter invalid archive entries, then slice to
   `MAX_ARCHIVED_CONVERSATIONS`.
6. Never persist or load a `streaming` flag — it is not part of `ChatMessage`.

`saveWorkspace` — defensive, must never throw:

- serialize `{ version: 1, active: trim(active), archive: archive.slice(0, 20).map(trim) }`, where
  `trim` keeps the last `MAX_STORED_MESSAGES` messages;
- `try { localStorage.setItem(...) } catch { return false }`; return `true` on success.
- Quota or private-mode failures are expected; the app keeps working without persistence. Do not log
  on every failure (no console noise).

`crypto.randomUUID()` is available in the browser and in Node 19+; still, only call
`newConversation()` from event handlers/effects, not from module scope.

Storage contains the full `sources` (including article text) because reopening a conversation must
render citations and the inspector without re-querying the API. That is why the caps exist.

What is **not** persisted: the theme (separate key), the law selection, the scroll position, the
in-flight `AbortController`, and any `streaming` state.

Privacy: questions, answers and the retrieved article excerpts are stored in plain text in the
browser profile. They are never sent anywhere beyond the normal `/api/ask` call, and there is no
"delete history" UI in v1 — clearing site data removes them. Do not add analytics or sync.

### 4.5 `frontend/src/lib/format.ts` (new)

```ts
export function formatScore(score: number): string
// Intl.NumberFormat('pt-BR', { minimumFractionDigits: 3, maximumFractionDigits: 3 })

export function plural(count: number, singular: string, plural: string): string
// `${count} ${count === 1 ? singular : plural}`

export function countUniqueSources(messages: ChatMessage[]): number
// unique `${law}|${normalizeArticle(article)}` across all sources, using lib/lawref
```

Keep these pure and tiny. `countUniqueSources` imports `citationKey` from `./lawref` (it is exported
there) — reuse it, do not reimplement normalization.

### 4.6 `frontend/src/components/icons.tsx` (new)

Inline SVG components, `currentColor`, `strokeWidth={2}`, `aria-hidden="true"`, size via `className`
(default `size-4`). Export exactly:

```ts
PlusIcon, CheckIcon, ArrowUpIcon, StopIcon, SunIcon, MoonIcon, MenuIcon,
ChevronDownIcon, ExternalLinkIcon, SourceIcon
```

Copy path data from `docs/design/chat-options.html` where available (plus, check, arrow-up, sun, moon,
chevron). `StopIcon` is a filled rounded square: `<rect x="6" y="6" width="12" height="12" rx="2" />`
with `fill="currentColor"` and no stroke. `MenuIcon` is three 2px lines. `SourceIcon` is a small
document/book glyph (three stacked lines inside a page outline).

Do not add an icon dependency.

### 4.7 `frontend/src/components/theme-toggle.tsx` (new)

A compact two-button segmented control (sun = light, moon = dark).

```tsx
interface ThemeToggleProps {
  className?: string
}
```

Markup:

```tsx
<div role="group" aria-label="Tema" className="flex items-center gap-0.5 rounded-lg border border-line bg-surface/60 p-[3px]">
  <button type="button" onClick={() => choose('light')} aria-pressed={mounted ? theme === 'light' : undefined}
    aria-label="Tema claro" title="Tema claro"
    className="focus-ring grid size-[26px] place-items-center rounded-md text-faint transition-colors hover:text-ink">
    <SunIcon className="size-[15px]" />
  </button>
  <button type="button" … aria-label="Tema escuro" title="Tema escuro">
    <MoonIcon className="size-[15px]" />
  </button>
</div>
```

Active style: `aria-pressed` alone is not enough for Tailwind; add `aria-pressed:bg-line/70 aria-pressed:text-ink`
or compute the class. Use the `aria-pressed:` variant form and verify it compiles:

```tsx
className="… aria-pressed:bg-line/70 aria-pressed:text-ink"
```

Hydration recipe (mandatory):

```tsx
const [mounted, setMounted] = useState(false)
const [theme, setTheme] = useState<Theme>('light')

useEffect(() => {
  setTheme(currentTheme())
  setMounted(true)
}, [])
```

Rendering `aria-pressed={mounted ? … : undefined}` and the same visual classes avoids a hydration
mismatch, because the server and the first client render are identical.

Behavior:

- Click → `const next = theme === 'light' ? 'dark' : 'light'`; `applyTheme(next)`; `setTheme(next)`.
- Only one button acts; there is no cycling.
- The toggle never sends anything to the API.

### 4.8 `frontend/src/components/law-list.tsx` (replaces `law-filter.tsx` behavior)

Vertical checklist for the rail. Same props as today plus `variant`:

```tsx
interface LawListProps {
  laws: LawSummary[]
  selected: ReadonlySet<string>
  status: LawFilterStatus
  onToggle: (slug: string) => void
  onRetry: () => void
}
```

Layout:

```
Leis                              8 de 9
[✓] Constituição Federal             8
[✓] CDC                             12
…
[ ] Código Tributário                0
```

- Header row: label "Leis" (uppercase, 10 px, tracking) and `selected.size` de `laws.length` on the
  right, `text-faint`.
- Each row is a `<button type="button" role="checkbox" aria-checked={checked} data-law={slug}>`
  full width, 5 px vertical padding, rounded, hover `bg-surface/60`.
- Checkbox square: 14 px, `rounded-[3px]`, border `line-strong`; when checked `bg-accent border-accent`
  with a white/on-accent check icon. Unchecked rows use `text-faint` for the name; checked use `text-ink`.
- `chunk_count` on the right in `text-faint text-[10.5px]`, with
  `title={`${chunk_count} trechos indexados`}` and an `aria-label` on the row that includes it.
- Locked row (last selected law): `disabled`, `cursor-not-allowed`, `opacity-60`, `title="Mantenha ao
  menos uma lei selecionada"` (existing behavior).
- Loading: a single "carregando…" line. Error: "não foi possível carregar." + "Tentar novamente"
  button (accent underline). Ready + empty: "nenhuma lei indexada".
- No horizontal wrapping; long law names use `truncate` with `title={law.title}`.

Do not change `handleToggleLaw` semantics: clicking the last checked law is a no-op.

### 4.9 `frontend/src/components/conversation-rail.tsx` (new)

```tsx
interface ConversationRailProps {
  activeTitle: string
  activeId: string
  hasMessages: boolean
  streaming: boolean
  archive: Conversation[]
  laws: LawSummary[]
  selected: ReadonlySet<string>
  lawsStatus: LawFilterStatus
  onNewConversation: () => void
  onSelectConversation: (id: string) => void
  onToggleLaw: (slug: string) => void
  onRetryLaws: () => void
  onClose?: () => void          // only the dialog instance passes this
}
```

Structure (`<div className="flex h-full min-h-0 flex-col gap-[18px] p-4">`):

1. **Brand** — 24 px accent square with "LR" (10 px bold, `text-on-accent`), name "Lei RAG" 13.5 px
   semibold, subtitle "Legislação federal" 10.5 px faint.
2. **Nova consulta** — full-width button, `bg-accent text-on-accent rounded-[7px] py-2 text-[12.5px]
   font-semibold`, plus icon. `disabled` when `!hasMessages && !streaming`; disabled style
   `opacity-40 cursor-not-allowed`.
3. **Conversas** — only when `hasMessages || archive.length > 0`. Label row "Conversas". The active
   conversation is the first item, `aria-current="true"`, with a surface background and border. Archived
   items follow in order. Item: `truncate text-[12.5px]`, title attr = full title.
   - `onSelectConversation(conversation.id)` must select only archived items.
   - Empty archive: show a single muted line "As conversas desta sessão aparecem aqui." (only when the
     label is visible).
4. **Spacer** — `mt-auto` on the laws block so it sits at the bottom on tall screens.
5. **LawList**.
6. **Close button** — rendered only when `onClose` is passed (dialog instance): a small
   "Fechar" text button at the top-right of the brand row, `aria-label="Fechar painel"`.

The rail scrolls (`overflow-y-auto scroll-thin`) as a whole when the viewport is short. Do not make the
law list independently scrollable in v1.

### 4.10 `frontend/src/components/chat-thread.tsx` (new, optional split)

```tsx
interface ChatThreadProps {
  messages: ChatMessage[]
  streaming: boolean
  activeSource: { messageId: string; n: number } | null
  onActivateSource: (messageId: string, n: number) => void
  onPickQuestion: (question: string) => void
  scrollRef: RefObject<HTMLDivElement | null>
  bottomRef: RefObject<HTMLDivElement | null>
  onScroll: () => void
}
```

- Root: `<div ref={scrollRef} onScroll={onScroll} className="scroll-thin min-h-0 flex-1 overflow-y-auto">`.
- Inner: `mx-auto flex w-full max-w-[720px] flex-col gap-[22px] px-[26px] pt-[26px] pb-2`.
- Empty: `<EmptyState />` when `messages.length === 0`.
- Else map messages to `<ChatMessageView />`, passing `streaming={streaming && message.id === lastId}`
  and `activeN={activeSource?.messageId === message.id ? activeSource.n : null}`.
- Also pass `onActivateSource={(n) => onActivateSource(message.id, n)}` so the message component only
  deals with the source number and the page knows which message owns it.
- Always render `<div ref={bottomRef} />` at the end.
- `scrollIntoView` behavior: `behavior: 'smooth'` unless
  `matchMedia('(prefers-reduced-motion: reduce)').matches`, then `'auto'`.

`EmptyState` (same file or `components/empty-state.tsx`):

- Centered column, `max-w-[520px]`, `py-20`.
- Kicker "Consulta de legislação" (11 px, uppercase, faint).
- `<h1>` serif 28 px: "Pergunte sobre as leis federais brasileiras".
- Paragraph: "Respostas com base na Constituição Federal, CDC, CLT, Código Civil, Código Penal,
  LGPD, ECA e Lei do Inquilinato."
- Three example buttons (real, safe questions — no invented articles):
  - "Posso devolver um produto comprado pela internet?"
  - "Quanto tempo dura o aviso prévio?"
  - "O que a LGPD considera dado pessoal?"
  Clicking one sets the composer value and focuses the textarea. It must **not** send.
  To wire this, `EmptyState` receives `onPickQuestion: (question: string) => void`.

### 4.11 `frontend/src/components/chat-message.tsx` (rewrite)

Props:

```tsx
interface ChatMessageViewProps {
  message: ChatMessage
  streaming: boolean
  activeN: number | null
  onActivateSource: (n: number) => void
}
```

**UserMessage**

```tsx
<article className="flex justify-end">
  <div className="max-w-[460px] whitespace-pre-wrap break-words rounded-[10px]
                  rounded-br-[4px] border border-accent/20 bg-accent-soft px-3.5 py-3
                  text-[14.5px] leading-relaxed text-ink">
    {message.content}
  </div>
</article>
```

**AssistantMessage**

```tsx
<article className="flex items-start gap-2.5">
  <div className="mt-0.5 grid size-6 shrink-0 place-items-center rounded-md
                  bg-accent-soft text-[9px] font-bold tracking-wide text-accent-ink">LR</div>
  <div className="min-w-0 flex-1">
    <p className="mb-1.5 text-[11px] text-faint"><b className="font-semibold text-muted">Lei RAG</b> · buscou em {n} dispositivos</p>
    <div className="rounded-[10px] rounded-bl-[4px] border border-line bg-surface px-3.5 py-3
                    text-[14.5px] leading-[1.65] text-ink">
      … markdown, waiting, stopped, error …
      <div className="inline-sources"> <SourcesPanel … /> </div>
    </div>
    {isFollowUp && standaloneQuestion ? <p className="mt-2 text-[11px] text-faint">Busca: …</p> : null}
    {stopped ? <p className="mt-2 text-[11px] text-faint">Resposta interrompida.</p> : null}
  </div>
</article>
```

- Remove the in-bubble "Parar" link; the composer owns stop (§4.14).
- The "buscou em N dispositivos" line uses `sources.length`; while waiting, use
  "buscando nas leis…". Never display a number before `sources` arrives.
- `waiting = streaming && content === '' && !error` → "Buscando nas leis…" (muted, 13.5 px).
- Error: `role="alert"`, `text-danger text-sm`.
- `error` and `stopped` never both shown.
- Inline sources panel receives `active={activeN}` and `onSelectSource`; that handler calls
  `onActivateSource(n)`, sets `sourcesOpen` to `true` and appends `n` to `expandedSources` when it is
  not already there.
- Clicking a citation uses the same handler. Keep local state for `sourcesOpen` and `expandedSources`.

### 4.12 `frontend/src/components/markdown.tsx` (edit)

Change the `a` renderer and replace the hard-coded color classes (see the list below).

- If `citationNumber(href)` is a number and `onCitationClick` exists, render:

```tsx
<button type="button" onClick={() => onCitationClick(n)}
  className="focus-ring mx-px inline-flex items-baseline gap-1 rounded-[4px] border
             border-accent/20 bg-accent-soft px-1.5 py-px align-baseline text-[11.5px]
             font-semibold leading-[1.5] text-accent-ink transition-colors hover:border-accent">
  {label}
</button>
```

`label` = `citationLabel(children)`:

```ts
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
```

- Keep the external-link branch as today, but with tokens: `text-accent hover:text-ink`.
- Remove the `decoration-emerald-*` classes.
- Replace all `stone-*` / `white` / `black` classes with tokens:
  - `strong`: `text-ink`
  - `blockquote`: `border-line-strong text-muted`
  - `code`: `bg-accent-soft/60` (inline)
  - `pre`: `bg-[#10161b] text-[#e6ebf0]` (keep a fixed dark code block in both themes; it reads as code)
  - `hr`: `border-line`
  - headings: `text-ink`
- Do not add raw HTML support or new Markdown plugins.

### 4.13 `frontend/src/components/sources-panel.tsx` (adapt)

Props (add controlled selection; keep the rest):

```tsx
interface SourcesPanelProps {
  sources: AskSource[]
  open: boolean
  expanded: number[]
  active: number | null
  onToggleOpen: () => void
  onToggleSource: (n: number) => void
  onSelectSource: (n: number) => void
  registerSource: (n: number, element: HTMLLIElement | null) => void
}
```

- Header button: "Mostrar fontes (n)" / "Ocultar fontes (n)", `text-[11px] font-medium text-muted`.
- Item: `rounded-lg border px-3 py-2`; active → `border-accent bg-accent-soft/60`; otherwise
  `border-line bg-canvas/60`.
- Title: `{n}.` in faint, `{law}, {article}` in ink. Right side: `similaridade {formatScore(score)}`
  when `score > 0`, else "busca textual" in faint. Use `text-[10.5px]`.
- Path line: `text-[11px] text-faint` (hide when empty).
- Buttons: "Ver trecho"/"Ocultar trecho"; "Abrir no Planalto ↗" (only when `source.url`).
- Excerpt: `whitespace-pre-wrap border-t border-line pt-2 text-[13px] leading-relaxed text-muted`.
- Make the item's number/title row a `<button type="button">` that calls `onSelectSource(source.n)`
  (the chips already select, this is just a second path).
- `scrollIntoView` on active change stays, guarded by `sourcesOpen` (existing effect).

Reference tokens, not `stone-*`.

### 4.14 `frontend/src/components/composer.tsx` (new)

```tsx
interface ComposerProps {
  value: string
  streaming: boolean
  laws: LawSummary[]
  selectedCount: number
  textareaRef: RefObject<HTMLTextAreaElement | null>
  onChange: (value: string) => void
  onSend: () => void
  onStop: () => void
  onSubmit: (event: FormEvent<HTMLFormElement>) => void
  onKeyDown: (event: KeyboardEvent<HTMLTextAreaElement>) => void
}
```

- Wrapper: `shrink-0 px-[26px] pb-4 pt-2 composer-fade` (gradient from the canvas).
- Meta row above the box: left "Escopo: **{selectedCount} de {laws.length} leis**"; right
  "Enter envia · Shift+Enter quebra linha" (`text-[10.5px] text-faint`).
  Hide the left scope until `laws.length > 0` (loading/error), and hide the right hint below 640 px.
- Box: `flex items-end gap-2.5 rounded-[10px] border border-line-strong bg-surface p-2 pl-3
  shadow-(--shadow-2) focus-within:border-accent` (use `style={{ boxShadow: 'var(--shadow-2)' }}` if
  the arbitrary shadow class does not compile).
- `<textarea rows={1}>` with the existing auto-grow markup: `max-h-40 min-h-11 flex-1 resize-none
  border-0 bg-transparent px-0 py-1 text-[13.5px] leading-6 outline-none placeholder:text-faint`.
  Keep `aria-label="Sua pergunta"`, placeholder "Pergunte sobre as leis…".
- Action button: 32×32, rounded-[7px], `bg-accent text-on-accent`.
  - When `streaming`: `aria-label="Parar resposta"`, `title="Parar"`, `StopIcon`, always enabled.
  - Otherwise: `aria-label="Enviar"`, `disabled={!value.trim()}`, `ArrowUpIcon`.
- The form still submits through `onSubmit`; Enter/Shift+Enter logic stays in `Home` and is passed as
  `onKeyDown` (do not duplicate it inside the composer).
- The disclaimer moves below the composer:
  `text-center text-[10.5px] text-faint mt-2`: "Respostas informativas; não substituem orientação
  jurídica."

Composer must be inside the center column, not fixed to the viewport, so the inspector stays visible.

### 4.15 `frontend/src/components/source-inspector.tsx` (new)

```tsx
interface SourceInspectorProps {
  message: ChatMessage | null      // the message that owns the active source
  activeN: number | null
  onSelect: (n: number) => void
}
```

Layout (`aside.inspector flex min-h-0 flex-col gap-3.5 border-l border-line bg-surface p-4 scroll-thin
overflow-y-auto`):

- Header row: "FONTE ATIVA" label (10 px uppercase faint) + score tag
  (`bg-accent-soft text-accent-ink rounded px-1.5 py-0.5 text-[10px] font-semibold`).
- Title: `{law} · {article}`, `font-serif text-[17px] font-semibold leading-tight`.
- Sub: `{path}` when present, `text-[11px] text-faint`.
- Excerpt: `text-[13px] leading-[1.66] text-muted border border-line rounded-lg p-3 bg-canvas/55
  whitespace-pre-wrap` with the **full** `source.content` (not truncated).
- "Abrir no Planalto ↗" when `url` (accent, small underline).
- Divider, then "OUTRAS FONTES" and the remaining sources of the same message as buttons:
  number badge + `law · article`. Clicking calls `onSelect(n)`.
- Empty state (no active message or message without sources): centered muted text
  "Selecione uma citação para ver o dispositivo." plus a hint
  "Clique em uma citação na resposta ou em uma fonte da lista."
- Score tag: `similaridade {formatScore(score)}` when `> 0`; "busca textual" otherwise.

Use the score of the active source, not the message. Do not render the inspector content for a source
that is not in the message.

### 4.16 `frontend/src/routes/index.tsx` (rewrite)

Top-level layout:

```tsx
<div className="flex h-dvh flex-col overflow-hidden bg-canvas text-ink">
  <div className="workspace-grid min-h-0 flex-1">
    <aside className="rail-desktop min-h-0">
      <ConversationRail … />
    </aside>

    <main className="flex min-h-0 min-w-0 flex-col bg-canvas">
      <ChatHeader … />
      <ChatThread … />
      <Composer … />
    </main>

    <SourceInspector … />
  </div>

  <dialog ref={railDialogRef} className="rail-dialog" aria-label="Conversas e leis">
    <div className="h-full overflow-y-auto scroll-thin">
      <ConversationRail … onClose={() => railDialogRef.current?.close()} />
    </div>
  </dialog>
</div>
```

`ChatHeader` can be a local function in `index.tsx` (it is small) or a component; spec for a local one:

- Sticky is unnecessary: the header is a flex child that never scrolls (the thread scrolls).
- `flex shrink-0 items-center justify-between gap-4 border-b border-line bg-surface px-[26px] py-3`.
- Left: on < 880 px a menu button (`MenuIcon`, `aria-label="Abrir painel de conversas"`, calls
  `railDialogRef.current?.showModal()`), always visible below 880 and hidden above via
  `rail-desktop`-style CSS? Use `className="focus-ring -ml-1 grid size-8 place-items-center rounded-md
  text-muted hover:text-ink min-[880px]:hidden"`. Tailwind arbitrary min-width variant is fine; if it
  does not compile, add `.rail-open-button { display: grid } @media (min-width:880px){ .rail-open-button
  { display:none } }` to styles.css and use it.
- Title: `title` state, `text-[13.5px] font-semibold truncate max-w-[52vw]`.
- Subtitle: `{plural(userTurns, 'pergunta', 'perguntas')} · {plural(uniqueSources, 'fonte', 'fontes')}`,
  `text-[11px] text-faint mt-0.5`. Hide it entirely when `messages.length === 0`.
- Right: scope `• {selected.size} de {laws.length} leis` (dot in accent) and `<ThemeToggle />`.
  Hide the scope until `lawsStatus === 'ready' && laws.length > 0` (never show "0 de 0").
- On mobile the subtitle may hide with `max-[560px]:hidden`.

Handlers (adapt existing code, do not rewrite the streaming logic):

```ts
function handleSend() {
  // identical to today, plus:
  if (messages.length === 0) setTitle(titleFromQuestion(question))
  setActiveSource(null) // let the new answer's first source take over
  // after setMessages(...), if activeSource is null, leave it; the sources handler will set it
}

function handleNewConversation() {
  abortRef.current?.abort()
  abortRef.current = null
  if (messages.length > 0) {
    setArchive((current) => archiveConversation(current, {
      id: conversationId, title, messages,
    }))
  }
  setMessages([])
  setInput('')
  setStreaming(false)
  setConversationId(crypto.randomUUID())
  setTitle(NEW_CONVERSATION_TITLE)
  setActiveSource(null)
  stickToBottomRef.current = true
  textareaRef.current?.focus()
}

function handleSelectConversation(id: string) {
  const picked = archive.find((conversation) => conversation.id === id)
  if (!picked) return
  abortRef.current?.abort()
  abortRef.current = null
  const currentHasMessages = messages.length > 0
  setArchive((current) => {
    const without = current.filter((conversation) => conversation.id !== id)
    const withCurrent = currentHasMessages
      ? archiveConversation(without, { id: conversationId, title, messages })
      : without
    return withCurrent
  })
  setMessages(picked.messages)
  setConversationId(picked.id)
  setTitle(picked.title)
  setStreaming(false)
  setActiveSource(null)
  stickToBottomRef.current = true
}

function handleActivateSource(messageId: string, n: number) {
  setActiveSource({ messageId, n })
}

function handlePickQuestion(question: string) {
  setInput(question)
  textareaRef.current?.focus()
}
```

Persistence effects (add next to the other effects, in this order) — **only when W0 found no store**.
If a store exists, these effects are replaced by the store's contract; do not add them as a fallback.

```tsx
// 1) Load once, after hydration. Never read localStorage during render or on the server.
useEffect(() => {
  const stored = loadWorkspace()
  if (stored) {
    setMessages(stored.active.messages)
    setConversationId(stored.active.id)
    setTitle(stored.active.title)
    setArchive(stored.archive)
  }
  setHydrated(true)
}, [])

// 2) Persist after the load finished and only between streams. While tokens arrive,
//    `streaming` is true, so this writes once when the answer ends (or is stopped).
useEffect(() => {
  if (!hydrated || streaming) return
  saveWorkspace({
    version: WORKSPACE_STORAGE_VERSION,
    active: { id: conversationId, title, messages },
    archive,
  })
}, [hydrated, streaming, conversationId, title, messages, archive])
```

Rules:

- Use `loadWorkspace()`/`saveWorkspace()` only; never `localStorage` directly in the page.
- Do **not** initialize `messages`/`archive` with `loadWorkspace()` in `useState`: the server rendered
  the empty shell and a different first client render causes a hydration mismatch. The load effect
  runs after hydration (a harmless empty frame is acceptable).
- Do **not** remove the `!streaming` guard: writing on every token is wasteful and can hit the quota.
- The stored conversation is the source for a reload; the server remains stateless and only receives
  `history[]` from the restored messages.
- Two tabs of the app share the key; the last write wins. This is accepted for v1 (document it in the
  BACKLOG evidence, do not build cross-tab sync).

`onSources` handler addition:

```ts
onSources: (sources) =>
  patchMessage(assistantId, (message) => ({ ...message, sources }))
```
then, once the message is updated (inside the same callback, after computing), if `sources.length > 0`:

```ts
setActiveSource((current) => current ?? { messageId: assistantId, n: sources[0].n })
```

Do not auto-select on every sources event if the user already selected another source.

Derived values:

```ts
const activeMessage = activeSource
  ? messages.find((message) => message.id === activeSource.messageId) ?? null
  : lastAssistantWithSources(messages)
const activeN = activeSource?.n ?? activeMessage?.sources?.[0]?.n ?? null
```

`Array.prototype.findLast` is ES2023 but the TS lib is ES2022. Do not use it; use this helper:

```ts
function lastAssistantWithSources(messages: ChatMessage[]): ChatMessage | null {
  for (let i = messages.length - 1; i >= 0; i -= 1) {
    const message = messages[i]
    if (message.role === 'assistant' && message.sources?.length) return message
  }
  return null
}
```

Auto-scroll effect, textarea auto-grow effect, `handleScroll`, `handleKeyDown`, `handleSubmit`,
`handleToggleLaw`, `handleRetryLaws` stay as they are (move nothing into child components except the
JSX).

### 4.17 `frontend/src/components/chat-thread.tsx` naming

If splitting feels risky, keep the thread JSX inside `index.tsx`. Do not duplicate state. The same
applies to `ChatHeader`. The only **required** new components are `ThemeToggle`, `ConversationRail`,
`LawList`, `SourceInspector`, `Composer` and `icons.tsx`; `ChatThread` is a convenience.

---

## 5. Visual specification (copy these values)

### 5.1 Layout

```
Desktop ≥ 1120 px
┌────────────┬────────────────────────────────────────┬─────────────────┐
│  248 px    │              flexible                  │     300 px      │
│  rail      │  header 56 px                          │  inspector      │
│  bg rail   │  thread (scrolls)                      │  bg surface     │
│  border-r  │    max-width 720 px, centered          │  border-l       │
│            │  composer + disclaimer                 │                 │
└────────────┴────────────────────────────────────────┴─────────────────┘
```

- 880–1119 px: rail 232 px + chat; inspector hidden; inline sources visible.
- < 880 px: chat only; rail in `<dialog>`; inline sources visible.
- The page never scrolls (`h-dvh overflow-hidden`); only the thread, the rail and the inspector scroll.
- Every grid/flex child that must scroll needs `min-h-0` and `min-w-0`.

### 5.2 Type scale

| Element | Family | Size / line-height | Weight | Color |
|---|---|---|---|---|
| Brand name | sans | 13.5 / 1.2 | 600 | ink |
| Brand sub | sans | 10.5 | 400 | faint |
| Section label (rail/inspector) | sans | 10, uppercase, tracking .13em | 400 | faint |
| Rail conversation | sans | 12.5 / 1.35 | 400 (active 500) | muted (active ink) |
| Law row | sans | 12.5 | 400 | ink / faint when unchecked |
| Law count | sans | 10.5, tabular nums | 400 | faint |
| Chat title | sans | 13.5 | 600 | ink |
| Chat subtitle | sans | 11 | 400 | faint |
| Message text | sans | 14.5 / 1.65 | 400 | ink |
| Message author | sans | 11 | 500 | muted/faint |
| Citation chip | sans | 11.5 / 1.5 | 600 | accent-ink |
| Inspector title | serif | 17 / 1.25 | 600 | ink |
| Inspector excerpt | sans | 13 / 1.66 | 400 | muted |
| Composer | sans | 13.5 | 400 | ink |
| Disclaimer | sans | 10.5 | 400 | faint |
| Empty title | serif | 28 | 600 | ink |

Use `font-serif` for `h1`/inspector title only. Do not add a webfont.

### 5.3 Shape and elevation

- Bubbles: 10 px radius, 4 px on the speaker's bottom corner.
- Buttons: 7 px. Chips: 4 px. Law checkbox: 3 px. Avatar: 6 px.
- Inspector excerpt: 8 px. Composer: 10 px.
- Shadows: only the composer (`--shadow-2`) and the home button (`--shadow-3` if needed). Do not add
  shadows to bubbles or cards; use 1 px borders.
- Transitions: `transition-colors duration-150` on interactive elements only.

### 5.4 Spacing

- Rail: 16 px padding, 18 px vertical gaps, 14 px law row rhythm.
- Header: 12 px vertical, 26 px horizontal.
- Thread: 26 px horizontal, 26 px top, 22 px between messages.
- Composer area: 26 px horizontal, 8 px top, 16 px bottom.
- Inspector: 16 px padding, 14 px gaps.

### 5.5 Color rules

- Never hard-code hex values in components; use token utilities.
- `bg-accent` is the primary action. Its text is always `text-on-accent`.
- `bg-accent-soft` marks selection/identity (user bubble, active source, chips, avatar).
- Borders: `border-line` by default, `border-line-strong` for inputs/composer, `border-accent` for
  active/focus states.
- Error text: `text-danger`. Never red backgrounds.
- Dark theme changes only tokens. If you find yourself writing `dark:`, you are doing it wrong.

---

## 6. Strings (pt-BR, use exactly)

| Context | String |
|---|---|
| Brand subtitle | `Legislação federal` |
| New conversation | `Nova consulta` |
| Rail section | `Conversas` |
| Rail empty | `As conversas desta sessão aparecem aqui.` |
| Laws section | `Leis` |
| Laws loading | `carregando…` |
| Laws error | `não foi possível carregar.` + `Tentar novamente` |
| Laws empty | `nenhuma lei indexada` |
| Law count tooltip | `{n} trechos indexados` |
| Law locked tooltip | `Mantenha ao menos uma lei selecionada` |
| Scope | `Escopo: {x} de {y} leis` |
| Header scope | `{x} de {y} leis` |
| Composer hint | `Enter envia · Shift+Enter quebra linha` |
| Placeholder | `Pergunte sobre as leis…` |
| Send | `Enviar` |
| Stop | `Parar` / `Parar resposta` |
| Disclaimer | `Respostas informativas; não substituem orientação jurídica.` |
| Waiting | `Buscando nas leis…` |
| Stopped | `Resposta interrompida.` |
| Follow-up line | `Busca: {standalone_question}` |
| Inspector label | `Fonte ativa` |
| Inspector others | `Outras fontes` |
| Inspector empty | `Selecione uma citação para ver o dispositivo.` |
| Inspector empty hint | `Clique em uma citação na resposta ou em uma fonte da lista.` |
| Planalto link | `Abrir no Planalto` |
| Similarity | `similaridade {0,000}` |
| Text search fallback | `busca textual` |
| Sources toggle | `Mostrar fontes ({n})` / `Ocultar fontes ({n})` |
| Expand source | `Ver trecho` / `Ocultar trecho` |
| Theme group label | `Tema` |
| Light | `Tema claro` |
| Dark | `Tema escuro` |
| Menu button | `Abrir painel de conversas` |
| Close drawer | `Fechar painel` |
| Empty title | `Pergunte sobre as leis federais brasileiras` |
| Empty kicker | `Consulta de legislação` |
| Empty body | `Respostas com base na Constituição Federal, CDC, CLT, Código Civil, Código Penal, LGPD, ECA e Lei do Inquilinato.` |
| Titles | `Nova consulta` |

All user-facing text is Portuguese. Code, comments and docs are English.

---

## 7. Accessibility requirements

- Every icon-only button gets `aria-label` and `title`.
- The theme control is a `role="group"` with two `aria-pressed` buttons.
- Law rows are `role="checkbox"` with `aria-checked`; the disabled last law keeps its label.
- The drawer is a native `<dialog>` opened with `showModal()` (focus trap, Esc, inert background).
  Give it `aria-label="Conversas e leis"`.
- The active rail item uses `aria-current="true"`.
- The sources toggle uses `aria-expanded`; each source item expands with its own `aria-expanded`.
- The thread is a `<main>`; messages are `<article>`; do not use `role="log"` (screen readers would
  re-announce every token).
- Errors use `role="alert"`.
- Focus is always visible via `.focus-ring`. Do not remove outlines without a replacement.
- Contrast: verify the token pairs with a contrast checker (AA, 4.5:1 for body text). The provided
  tokens were chosen for this; report any pair that fails.
- Keep the DOM order: rail → chat → inspector, so keyboard order matches visual order.

---

## 8. Responsive behavior

| Width | Rail | Inspector | Sources |
|---|---|---|---|
| ≥ 1120 px | fixed 248 px | fixed 300 px | inspector only; inline panel hidden by `.inline-sources` |
| 880–1119 px | fixed 232 px | hidden (CSS) | inline panel under the message |
| < 880 px | `<dialog>` drawer via menu button | hidden | inline panel |
| < 640 px | drawer, full-height | hidden | inline; header hint hidden; thread padding 16 px |

Drawer details:

- The menu button lives in the header, visible only < 880 px.
- `railDialogRef.current?.showModal()`; close via the rail's "Fechar" button, Esc, or backdrop click.
  Native `<dialog>` already closes on Esc; add an `onClick` on the dialog that closes when the click
  target is the dialog itself (backdrop), not a child.
- After closing, focus returns to the menu button automatically with native `<dialog>`.
- Selecting a conversation or toggling a law does not close the drawer except when
  `onSelectConversation` runs: call `railDialogRef.current?.close()` after selecting (specified because
  the chat behind is inert while the dialog is open).

When the drawer is open and the user selects a conversation, the dialog closes first, then the state
updates. Implementation order does not matter, but do both.

---

## 9. Behavior matrix (verify each manually)

| Action | Expected |
|---|---|
| First load | Theme = OS preference; nothing flashes; no hydration warning in console |
| Click sun/moon | Whole UI switches instantly; `localStorage["leirag-theme"]` set |
| Reload | Chosen theme restored before paint |
| Delete the key + OS dark | Loads dark |
| Send first question | User bubble right, assistant bubble left; header title becomes the question (truncated) |
| Tokens arrive | Text appends; scroll sticks if at bottom; "Buscando nas leis…" disappears |
| Sources arrive | Chips clickable; inspector auto-selects source 1; score shown only if > 0 |
| Click a chip | Chip focuses; inline panel opens/expands (small screens); inspector switches (large) |
| Sources toggle | Panel expands/collapses; active item highlighted; scrolls into view |
| Stop | Composer button becomes stop; click aborts; partial answer kept; "Resposta interrompida." |
| Enter / Shift+Enter | Send / newline; IME composition never sends |
| Long input | Textarea grows to 160 px then scrolls |
| Last law uncheck | Disabled, cannot uncheck; scope never "0 de N" |
| Deselect some laws | Scope updates; next request sends only those slugs |
| New consulta | Active conversation moves to "Conversas" (persisted), empty state returns, new id, focus in composer |
| Select archived | Messages/title/id restored; active source reset; can continue the conversation |
| Reload | Active conversation and archive restored from the store chosen in W0 (`localStorage` fallback); scroll position and any in-flight stream are not |
| Continue after reload | Same `conversation_id` and `history[]` as before the reload; follow-ups keep context |
| (fallback) Corrupted / old storage | App starts on a clean "Nova consulta"; no crash, no console error |
| (fallback) Storage full or disabled | Chat still works for the session; persistence silently fails; no console spam |
| API down | Error message inside the assistant bubble; composer usable again |
| Laws API down | Rail shows error + retry; sending still works with no filter |
| Resize below 880 | Rail disappears; menu button opens drawer; inspector hidden; sources inline |
| Dark mode | All surfaces/tokens switch; charts none; no white flashes or unstyled areas |

---

## 10. Known pitfalls (read before coding)

1. **Tailwind v4 `@theme inline`**: tokens must be declared after `:root`/`[data-theme]`? Order does
   not matter for CSS variables, but the `@theme` block must reference `var(--…)` with `inline`.
   If utilities like `bg-canvas` do not exist, the `@theme` block is missing or spelled wrong.
2. **`import type`** is required by `verbatimModuleSyntax`. Type-only imports without `type` fail the
   build.
3. **`noUnusedLocals` / `noUnusedParameters`** are on. Remove unused imports/props before committing.
4. **`Array.prototype.findLast` is not in the ES2022 lib.** Use the manual loop from §4.16.
5. **SSR**: never touch `window`, `document`, `localStorage` or `matchMedia` during render. Use
   `useEffect` or event handlers. `crypto.randomUUID()` in a lazy `useState` initializer already works
   (server and client ids are never rendered), keep that pattern.
6. **Hydration and theme**: the toggle must render identical markup on the server and the first client
   render. Use the `mounted` flag from §4.7, not `useState(() => currentTheme())`.
7. **Dialog**: `showModal()` throws if the dialog is already open. Guard with `if (!dialog.open)`.
8. **Streaming updates**: call `patchMessage` inside handlers; never store the assistant message in a
   second state. The sources callback must not overwrite `content`.
9. **Abort**: `handleSelectConversation` and `handleNewConversation` abort an in-flight request; the
   finally block must only reset `streaming` when `abortRef.current === controller` (already true).
10. **Do not reset `archive`** on send or on streaming updates.
11. **Do not move `textareaRef` into the composer component instance twice**: only the center composer
    is interactive. The dialog contains no composer.
12. **Duplicate rail**: render the rail twice (desktop + dialog). Do not use `id`s inside it.
13. **Scroll containers**: without `min-h-0` the thread grows the grid and the composer disappears.
14. **CSS class conflicts**: `.workspace-grid` sets the columns; do not also set `grid-cols-*` on the
    same element.
15. **`score` 0**: render "busca textual", never "0,000" as similarity.
16. **Chunk counts are not article counts**: label them "trechos indexados" in the tooltip/aria-label.
17. **Do not import the HTML mock** or copy its colors as inline styles. Use the tokens.
18. **No `dark:` variants.** If a color does not switch, a token is missing.
19. **`aria-pressed:bg-…`**: verify the compiled CSS in the browser. If the variant does not work,
    compute the class with a template string (`theme === 'dark' ? 'bg-line/70 text-ink' : ''`).
20. **Do not edit applied backend migrations or any Go file.** This plan is frontend-only.
21. **(Fallback only — skip items 21–27 when W0 found a store.)** Never read `localStorage` during
    render or SSR. `loadWorkspace()` runs in a mount effect; the page renders the empty shell first and
    replaces it after hydration.
22. **Guard the save effect with `hydrated`.** Declare the load effect before the save effect; without
    the guard the first run can write the empty initial state over the stored conversations.
23. **Do not persist during streaming.** The save effect returns while `streaming` is true and writes
    once when the turn ends (done, error or stop). Writing every token can exhaust the quota.
24. **Persist `sources`**, including `content` and `score`: after a reload the citation chips and the
    inspector must work without calling the API again.
25. **Version the storage** (`version: 1`, key `leirag-workspace`). A different version or malformed JSON
    means "ignore and start clean"; there is no migration. Bump both the key and the version if the
    shape ever changes.
26. **Quota / private mode**: `saveWorkspace` returns `false` and the app keeps working. Never let a
    storage exception break sending messages; do not log on every failure.
27. **Two tabs** share the key and the last write wins. Accepted for v1; do not add a `storage` event
    listener or cross-tab sync.

---

## 11. What NOT to copy from the mock

| Mock element | Why not |
|---|---|
| Sample Q&A about a sofa | Mock content; the app must render real API answers |
| Conversation titles "Horas extras…", "Multa de condomínio" | Fake history; only real user conversations appear |
| "2 turnos · 3 fontes consultadas" numbers | Must be derived from real state |
| "Compartilhar" | No feature exists; do not add a dead button |
| "Em resumo" callout | The model does not emit it; the answer is plain Markdown |
| Law counts 8/12/20… | Real values come from `chunk_count`; label them as chunks |
| Score 0,842 etc. | Real values come from `sources[].score` |
| Fixed 1000 px viewport layout | The app must be responsive |

---

## 12. Migration and rollback

- Work on a branch `phase-9/workspace-ui` created from `main`. Never commit to `main`.
- Rewrite in the order of §13 so the app builds after every task. Do not delete `law-filter.tsx`
  until `law-list.tsx` is wired (task W3); rename via `git mv` if you prefer, keeping history.
- If a task cannot reach visual parity, keep the previous component in place and report the blocker;
  do not half-migrate two layouts.
- Rollback is `git revert <commit>` per task; no data migration is involved. When the `localStorage`
  fallback is in use, the browser key `leirag-workspace` survives a code rollback and is simply ignored
  by a build that does not read it; clearing site data removes it.

---

## 13. Tasks (do one per turn)

Register these in `docs/PLAN.md` §13 as **Phase 9 — Workspace UI**, tasks 9.1–9.8, with the same
Verify steps. Tick only after the evidence is recorded.

### W0 — Pre-flight: conversation storage audit (gate, no code)

Do this **before W1** and record the output in `docs/BACKLOG.md` (it can share the W1 commit). It is
read-only: do not create tables, endpoints or storage. The result chooses D1.

Commands, from the repository root (use `rg`; on PowerShell without it, `Select-String -Path … -Pattern …`):

```bash
# 1) Does the schema already persist conversations/messages?
rg -n -i "conversation|message" backend/migrations backend/internal/store/queries backend/internal/store
# 2) Are there HTTP routes or handlers for conversations?
rg -n "conversation|/api/" backend/internal/httpapi backend/cmd/api
# 3) Does the frontend already read/write a conversation store?
rg -n "localStorage|indexedDB|idb|dexie|supabase|firebase|conversation" frontend/src frontend/package.json
# 4) What does the plan claim?
rg -n -i "conversation storage|conversations|messages table" docs/PLAN.md docs/BACKLOG.md
```

If (1) or (2) shows something, inspect the actual files and, when the database is already up, confirm
with `psql "$DATABASE_URL" -c '\dt'` and the relevant table definitions. Do not start a full ingest or
call the LLM for this audit.

Decision:

| Finding | Action |
|---|---|
| Tables + queries + documented, working HTTP endpoints | **Stop.** Use the existing store. Update §3.2/§4.4/§4.16 and PLAN §9 with the real contract, then implement. Do not add `localStorage`. |
| An existing client-side store already used by the app (IndexedDB, a shared module, etc.) | **Stop.** Use it as-is; if its shape differs from §4.4, update the plan first. Do not add a second store. |
| Tables/queries but no HTTP endpoints | **Stop and ask.** Missing endpoints are backend work outside this plan. |
| Endpoints but no tables, or an undocumented/partial store | **Stop and ask.** Do not guess the contract. |
| Nothing (only PLAN "later/optional" text or TODOs) | Record "no conversation store found" + commands/output in BACKLOG, then use the `localStorage` fallback in §4.4. |

A PLAN bullet, a TODO, or a commented-out route is **not** an existing store. Only working code counts.

### W1 (9.1) — Theme foundation

Files: `styles.css`, `lib/theme.ts`, `components/icons.tsx`, `components/theme-toggle.tsx`,
`routes/__root.tsx`.

Build: tokens for both themes, base CSS, theme module, icon set, toggle, inline init script.

Verify:
- `npx tsc --noEmit` and `npm run build` exit 0.
- `npm run dev`; toggle switches the page background between the two token sets; `localStorage` value
  changes; hard reload keeps the choice with no visible flash (throttle network in DevTools → record).
- Clear the key, emulate OS dark → page loads dark; emulate light → light.
- Console has no errors/warnings; no hydration mismatch.
- Record in BACKLOG: commands, exit codes, observed theme values, whether a flash was visible.

### W2 (9.2) — Workspace shell and header

Files: `routes/index.tsx` (layout only), `styles.css` if structural classes are missing,
`components/conversation-rail.tsx` (brand + new button + placeholder sections).

Build: the 3-column grid, center column with header (title/subtitle/scope/theme toggle), placeholder
rail and inspector (simple bordered blocks). Do not move the chat yet.

Verify: build + tsc; resize 1440/1000/800 and confirm column counts (3/2/1), no page scrollbar, the
header stays fixed while the thread area would scroll. Screenshot each width; record.

### W3 (9.3) — Law list in the rail

Files: `components/law-list.tsx`, `components/conversation-rail.tsx`, `routes/index.tsx`,
delete or empty `components/law-filter.tsx`.

Build: move the existing filter state/handlers into `LawList`; keep `lawFilterPayload` and the locked
last law. Add counts, loading/error/empty states.

Verify: with the real API running, deselect all but CDC in the browser → scope shows "1 de 9"; inspect
the `/api/ask` payload (`laws:["cdc"]`) in DevTools; sources are CDC-only; the last box cannot be
unchecked. Record the request payload and observed sources.

### W4 (9.4) — Thread, empty state, composer, message bubbles

Files: `routes/index.tsx`, `components/chat-thread.tsx` (optional), `components/composer.tsx`,
`components/chat-message.tsx`.

Build: move the message list into the new shell, new bubble styles, empty state with example prompts,
composer with send/stop and scope line, disclaimer below.

Verify: real question streams; Enter/Shift+Enter; auto-grow; stop works and keeps partial text; follow-up
shows the "Busca:" line; header title updates on the first question. Record console/network behavior.

### W5 (9.5) — Citation chips and inline sources

Files: `components/markdown.tsx`, `components/sources-panel.tsx`, `components/chat-message.tsx`,
`lib/format.ts`.

Build: citation anchors become chips (brackets removed), tokens everywhere, controlled active item,
score formatting, "busca textual" fallback.

Verify: ask a question whose answer cites `[CDC, art. 49]`; the chip renders without brackets; clicking
it expands and scrolls to the source and highlights it; the Planalto link opens; a source with
`score === 0` (use `/api/search` with a direct article question if needed, or note when none appears)
shows "busca textual". Record observations.

### W6 (9.6) — Source inspector

Files: `components/source-inspector.tsx`, `routes/index.tsx`, `components/chat-message.tsx`.

Build: lift `activeSource` to the page, auto-select the first source of a new answer, render the
inspector, "Outras fontes" switching, empty state.

Verify: on a ≥1120 px window, ask a question, click chips and other sources; the inspector updates and
the inline panel is hidden; resize below 1120 → inspector disappears and the inline panel is usable.
Record screenshots/observations.

### W7 (9.7) — Conversation history, persistence, drawer, responsive polish

Files: `lib/conversations.ts`, `components/conversation-rail.tsx`, `routes/index.tsx`,
`components/chat-thread.tsx`, `styles.css`.

Build: archive and active conversation persisted in the store chosen by **W0**. If W0 found no store,
implement the `localStorage` fallback exactly as in §4.4/§4.16. If W0 found one, this plan must already
have been updated to its contract before this task starts; do not mix the two. Title derivation,
select/restore, "Nova consulta" archiving, the `<dialog>` drawer with menu/close/backdrop/Esc and
mobile paddings are independent of the store.

Verify: start two conversations, switch back, continue the second, confirm each keeps its own history
and `conversation_id` (inspect the `/api/ask` payload). Reload → the active conversation and the
archive are restored, and continuing it sends the same `conversation_id` and full `history[]`.
When using the fallback, inspect `localStorage["leirag-workspace"]`: version 1, active + archive, no
`streaming`. Clear the key → clean "Nova consulta". Put invalid JSON in the key → app starts clean
without a console error. Drawer opens below 880 px, focuses the close button, Esc/backdrop close it,
selecting closes it. Record.

### W8 (9.8) — Docs, accessibility and final pass

Files: `docs/PLAN.md` §9, `docs/BACKLOG.md`, any component touched by fixes.

Build: update PLAN §9 to describe the workspace UI and the theme; record the P9 checks; fix AA contrast
and focus issues found.

Verify:
- `npx tsc --noEmit` and `npm run build` exit 0.
- Full §9 behavior matrix executed with the real API and DB running.
- Console clean on load, send, stop, theme switch, drawer, conversation switch.
- CORS preflight still 204 (unchanged, but confirm no new headers).
- Lighthouse accessibility audit ≥ 95 on the local page (optional but recommended; report the score).
- Record the commands, outputs, and screenshots paths in `docs/BACKLOG.md`; update the PLAN checklist.

---

## 14. Verification commands (from `frontend/`)

```bash
npx tsc --noEmit
npm run build
```

Both must exit 0. `npm run build` also regenerates routes; the file `src/routeTree.gen.ts` must not
change (no new route).

Manual run:

```bash
# Terminal 1 (backend/)
make db-up
make migrate
make api

# Terminal 2 (frontend/)
npm run dev
```

Open `http://localhost:3000`. Do not add tests, do not run Vitest/Jest/Playwright.

Record in the final report:
- exact commands and exit codes;
- browser/console observations;
- the `/api/ask` payload for a filtered request;
- screenshots at 1440, 1000 and 800 px in light and dark (fit in the browser tab is fine);
- anything that deviated from this plan.

---

## 15. Documentation updates

Evidence is recorded **as each task lands**, not at the end:

1. **W1 commit** — add the "Phase 9 — Workspace UI" checklist (9.1–9.8) to `docs/PLAN.md` §13, with
   the task texts and Verify steps from §13 of this document. Tick 9.1 only after its evidence is in
   `docs/BACKLOG.md`.
2. **Every task** — append its row/entry to `docs/BACKLOG.md` with the commands, exit codes, browser
   observations and screenshot paths, and tick the matching PLAN checkbox in the same commit.
3. **W8 commit** — rewrite `docs/PLAN.md` §9 to describe the workspace UI and the theme (rail,
   inspector, chips, responsive rules), keeping the data-flow, SSE and citation paragraphs. Replace
   the "Conversation state lives in React state only (no persistence in v1)" sentence with the store
   chosen in W0: the existing store's real contract, or the `localStorage` fallback (versioned, capped,
   browser-only). Update the phase status lines in `docs/BACKLOG.md`.
4. `frontend/README.md` — only if a command changes (it does not). Skip otherwise.

Do not edit `AGENTS.md` for this work.

---

## 16. Acceptance criteria (phase done)

- [ ] Desktop shows the three columns exactly as option B: rail (brand, new, conversations, laws),
      center (header, thread, composer), inspector (active source + others).
- [ ] The theme toggle works, persists, follows the OS on first visit, and never flashes on reload.
- [ ] No component uses `stone-*`, `emerald-*`, `white`/`black` backgrounds, or `dark:` variants.
- [ ] Citations render as chips and drive the inspector; sources still expand inline on small screens.
- [ ] All existing chat behaviors work unchanged (streaming, stop, follow-up, filter, retry, errors).
- [ ] Conversation switching works with independent histories and ids, persisted through the store
      chosen in W0 (existing store, or the versioned/capped `localStorage` fallback) and restored after
      reload.
- [ ] 1440/1000/800 px layouts are usable with no horizontal scroll and no clipped composer.
- [ ] Keyboard-only pass: tab order, focus rings, drawer Esc, Enter/Shift+Enter, theme buttons.
- [ ] `npx tsc --noEmit` and `npm run build` exit 0; console clean.
- [ ] PLAN §9/§13 and BACKLOG updated with evidence; one commit per task.

---

## Appendix A — Token reference (copy/paste)

| Token | Light | Dark | Use |
|---|---|---|---|
| `--bg` / `canvas` | `#eef2f5` | `#0e1216` | page/chat background |
| `--surface` | `#ffffff` | `#151a1f` | header, bubbles, inspector |
| `--rail` | `#f7f9fb` | `#11161b` | left rail |
| `--ink` | `#16202a` | `#e6ebf0` | primary text |
| `--muted` | `#5c6c7a` | `#93a1ae` | secondary text |
| `--faint` | `#8fa0ae` | `#6d7b88` | meta text |
| `--line` | `#e2e8ee` | `#222a32` | borders/dividers |
| `--line-strong` | `#d3dae1` | `#2b343d` | input borders |
| `--accent` | `#0f6e8c` | `#63c3da` | primary actions/focus |
| `--accent-soft` | `#e3f1f6` | `#16323a` | selection/user bubble |
| `--accent-ink` | `#0a4c61` | `#a7dded` | text on accent-soft |
| `--on-accent` | `#ffffff` | `#10161b` | text on accent |
| `--danger` | `#b3261e` | `#f2b8b5` | errors |

## Appendix B — Utility cheat sheet

| Need | Classes |
|---|---|
| Card/panel | `rounded-[10px] border border-line bg-surface` |
| Muted text | `text-[11px] text-faint` |
| Section label | `text-[10px] uppercase tracking-[0.13em] text-faint` |
| Primary button | `rounded-[7px] bg-accent px-3 py-2 text-[12.5px] font-semibold text-on-accent hover:brightness-105 disabled:opacity-40 disabled:cursor-not-allowed` |
| Icon button | `focus-ring grid size-8 place-items-center rounded-md text-muted hover:bg-canvas hover:text-ink` |
| Chip | `rounded-[4px] border border-accent/20 bg-accent-soft px-1.5 py-px text-[11.5px] font-semibold text-accent-ink` |
| Truncate | `min-w-0 truncate` |
| Scroll area | `min-h-0 overflow-y-auto scroll-thin` |
| Focus | `focus-ring` (CSS class) |
| Divider | `h-px bg-line` |

## Appendix C — Reference screenshots

The mock lives at `docs/design/chat-options.html` (open it, press `B`). It is a single file with no
build step. Option B includes both themes via the sun/moon control in the top bar. Use it to compare
spacing and color, not to copy markup.

## Appendix D — Report template for each task

```
Task: 9.x <name>
Branch: phase-9/workspace-ui
Commit: <hash> <subject>

What changed:
- file: one line per file

Verification:
- `npx tsc --noEmit` → exit 0
- `npm run build` → exit 0
- Manual: <steps> → <observed result>
- Console: <errors/warnings>
- Screenshots: <paths>

Surprises / deviations:
- none

Next task: 9.y <name>
```

## Appendix E — `localStorage` schema (fallback only) and manual checks

Only relevant when W0 found no conversation store. Key: `leirag-workspace` — version: `1`.

```json
{
  "version": 1,
  "active": {
    "id": "7f3c2a9e-…",
    "title": "Posso devolver um produto comprado pela internet?",
    "messages": [
      { "id": "…", "role": "user", "content": "Posso devolver…" },
      {
        "id": "…",
        "role": "assistant",
        "content": "Sim. O CDC…",
        "standaloneQuestion": "…",
        "isFollowUp": false,
        "sources": [
          {
            "n": 1,
            "law": "CDC",
            "article": "Art. 49",
            "path": "…",
            "url": "https://…",
            "score": 0.842,
            "content": "Art. 49. O consumidor pode desistir…"
          }
        ]
      }
    ]
  },
  "archive": []
}
```

DevTools console checks (no code changes):

```js
JSON.parse(localStorage.getItem('leirag-workspace'))          // inspect structure/version
localStorage.setItem('leirag-workspace', '{')                // corrupt → reload → clean app, no crash
localStorage.removeItem('leirag-workspace')                  // clear → reload → clean app
```

Expected: no `streaming` field anywhere; the theme lives under `leirag-theme`; the law selection is not
stored.
