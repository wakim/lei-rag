export type AskRole = 'user' | 'assistant'

export interface AskHistoryEntry {
  role: AskRole
  content: string
}

export interface AskRequest {
  conversation_id: string
  question: string
  history?: AskHistoryEntry[]
  laws?: string[]
  // Rolling summary returned by an earlier meta event (task 9.9).
  history_summary?: string
}

export interface AskMeta {
  standalone_question: string
  // Present only when the server folded the first summarized_messages
  // history messages it received into a new rolling summary.
  history_summary?: string
  summarized_messages?: number
}

export interface AskSource {
  n: number
  law: string
  article: string
  path: string
  url: string
  score: number
  content: string
}

export interface AskUsage {
  prompt_tokens: number
  completion_tokens: number
  cost?: number
}

export interface AskDone {
  usage?: AskUsage
  latency_ms: number
  not_found: boolean
}

export interface AskHandlers {
  onMeta?: (meta: AskMeta) => void
  onSources?: (sources: AskSource[]) => void
  onToken?: (text: string) => void
  onDone?: (done: AskDone) => void
  onError?: (message: string) => void
}

export class AskError extends Error {
  readonly status?: number

  constructor(message: string, options: { status?: number; cause?: unknown } = {}) {
    super(message, options.cause === undefined ? undefined : { cause: options.cause })
    this.name = 'AskError'
    this.status = options.status
  }
}

interface SSEFrame {
  event: string
  data: string
}

const STREAM_ERROR_FALLBACK = 'Não foi possível concluir a resposta do modelo.'
const FRAME_SEPARATOR = /(?:\r\n|\r|\n){2,}/

// ask streams POST /api/ask into the handlers. It resolves after the done or
// error event; HTTP, malformed-stream and network failures reject with
// AskError. Cancelling signal rejects with the original AbortError.
export async function ask(
  request: AskRequest,
  handlers: AskHandlers,
  signal?: AbortSignal,
): Promise<void> {
  const baseURL = import.meta.env.VITE_API_URL
  if (!baseURL) {
    throw new AskError('VITE_API_URL não está configurada.')
  }

  let response: Response
  try {
    response = await fetch(`${baseURL.replace(/\/+$/, '')}/api/ask`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(request),
      mode: 'cors',
      signal,
    })
  } catch (error) {
    if (isAbortError(error)) {
      throw error
    }
    throw new AskError('Não foi possível conectar à API.', { cause: error })
  }

  if (!response.ok) {
    throw await responseError(response)
  }
  if (!response.body) {
    throw new AskError('A resposta da API não contém um stream.')
  }

  await consume(response.body, handlers)
}

async function consume(body: ReadableStream<Uint8Array>, handlers: AskHandlers): Promise<void> {
  const reader = body.getReader()
  const decoder = new TextDecoder('utf-8')
  let buffer = ''
  let terminal = false

  try {
    while (!terminal) {
      let result: ReadableStreamReadResult<Uint8Array>
      try {
        result = await reader.read()
      } catch (error) {
        if (isAbortError(error)) {
          throw error
        }
        throw new AskError('A conexão com a API foi interrompida.', { cause: error })
      }

      const { done, value } = result
      if (done) {
        break
      }

      // stream: true keeps an incomplete multi-byte sequence in the decoder
      // until the next chunk arrives.
      buffer += decoder.decode(value, { stream: true })
      const drained = drainFrames(buffer)
      buffer = drained.rest
      for (const frame of drained.frames) {
        terminal = dispatch(frame, handlers)
        if (terminal) {
          break
        }
      }
    }

    if (!terminal) {
      buffer += decoder.decode()
      const drained = drainFrames(buffer)
      for (const frame of drained.frames) {
        terminal = dispatch(frame, handlers)
        if (terminal) {
          break
        }
      }
    }
    if (!terminal && buffer.length > 0) {
      const frame = parseFrame(buffer)
      if (frame) {
        terminal = dispatch(frame, handlers)
      }
    }
    if (!terminal) {
      throw new AskError('A conexão terminou antes do evento done.')
    }
  } finally {
    reader.releaseLock()
  }
}

// drainFrames extracts every complete frame from buffer and returns the
// incomplete tail, which the caller keeps until more bytes arrive. The
// separator handles LF, CRLF and CR line endings, including a CRLF split
// across two network chunks.
function drainFrames(buffer: string): { frames: SSEFrame[]; rest: string } {
  const frames: SSEFrame[] = []

  while (true) {
    const match = FRAME_SEPARATOR.exec(buffer)
    if (!match) {
      break
    }
    const raw = buffer.slice(0, match.index)
    buffer = buffer.slice(match.index + match[0].length)
    const frame = parseFrame(raw)
    if (frame) {
      frames.push(frame)
    }
  }

  return { frames, rest: buffer }
}

function parseFrame(raw: string): SSEFrame | null {
  let event = 'message'
  const data: string[] = []

  for (const line of raw.split(/\r\n|\r|\n/)) {
    if (line === '' || line.startsWith(':')) {
      continue
    }

    const colon = line.indexOf(':')
    const field = colon === -1 ? line : line.slice(0, colon)
    let value = colon === -1 ? '' : line.slice(colon + 1)
    if (value.startsWith(' ')) {
      value = value.slice(1)
    }

    if (field === 'event') {
      event = value
    } else if (field === 'data') {
      data.push(value)
    }
  }

  if (data.length === 0) {
    return null
  }
  return { event, data: data.join('\n') }
}

// dispatch returns true for terminal events (done/error).
function dispatch(frame: SSEFrame, handlers: AskHandlers): boolean {
  switch (frame.event) {
    case 'meta':
      handlers.onMeta?.(parseData<AskMeta>(frame))
      return false
    case 'sources':
      handlers.onSources?.(parseData<AskSource[]>(frame))
      return false
    case 'token': {
      const payload = parseData<{ text?: unknown }>(frame)
      if (typeof payload.text !== 'string') {
        throw new AskError('Evento SSE inválido: token.')
      }
      handlers.onToken?.(payload.text)
      return false
    }
    case 'done':
      handlers.onDone?.(parseData<AskDone>(frame))
      return true
    case 'error': {
      const payload = parseData<{ message?: unknown }>(frame)
      const message = typeof payload.message === 'string' ? payload.message : ''
      const text = message.trim() === '' ? STREAM_ERROR_FALLBACK : message
      if (handlers.onError) {
        handlers.onError(text)
        return true
      }
      throw new AskError(text)
    }
    default:
      // Unknown events are ignored so new server events do not break old clients.
      return false
  }
}

function parseData<T>(frame: SSEFrame): T {
  try {
    return JSON.parse(frame.data) as T
  } catch {
    throw new AskError(`Evento SSE inválido: ${frame.event}.`)
  }
}

async function responseError(response: Response): Promise<AskError> {
  let message = `Falha na requisição (HTTP ${response.status}).`

  try {
    const body: unknown = await response.json()
    if (
      body !== null &&
      typeof body === 'object' &&
      'error' in body &&
      typeof body.error === 'string' &&
      body.error.trim() !== ''
    ) {
      message = body.error
    }
  } catch {
    // Non-JSON error bodies keep the status-based message.
  }

  return new AskError(message, { status: response.status })
}

function isAbortError(error: unknown): boolean {
  return (
    typeof error === 'object' &&
    error !== null &&
    'name' in error &&
    error.name === 'AbortError'
  )
}
