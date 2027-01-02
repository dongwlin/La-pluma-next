export interface SseEvent {
  readonly id?: string
  readonly event: string
  readonly data: string
}

export interface SseParserHandlers {
  readonly onEvent: (event: SseEvent) => void
  readonly onComment?: (comment: string) => void
}

export class SseFrameParser {
  private buffer = ''
  private eventType = ''
  private dataLines: string[] = []
  private lastEventId: string | undefined
  private pendingCR = false
  private readonly handlers: SseParserHandlers

  constructor(handlers: SseParserHandlers) {
    this.handlers = handlers
  }

  feed(chunk: string): void {
    if (!chunk) return
    let text = chunk
    if (this.pendingCR) {
      this.pendingCR = false
      if (text.startsWith('\n')) text = text.slice(1)
    }

    let start = 0
    for (let i = 0; i < text.length; i++) {
      const code = text.charCodeAt(i)
      if (code === 13 || code === 10) {
        this.buffer += text.slice(start, i)
        this.processLine(this.buffer)
        this.buffer = ''
        if (code === 13) {
          if (i + 1 < text.length) {
            if (text.charCodeAt(i + 1) === 10) i++
          } else {
            this.pendingCR = true
          }
        }
        start = i + 1
      }
    }
    if (start < text.length) {
      this.buffer += text.slice(start)
    }
  }

  flush(): void {
    if (this.buffer.length > 0) {
      this.processLine(this.buffer)
      this.buffer = ''
    }
    this.dispatchEvent()
  }

  private processLine(line: string): void {
    if (line === '') {
      this.dispatchEvent()
      return
    }
    if (line.startsWith(':')) {
      const comment = line.startsWith(': ') ? line.slice(2) : line.slice(1)
      this.handlers.onComment?.(comment)
      return
    }

    const colonIndex = line.indexOf(':')
    let field: string
    let value: string
    if (colonIndex === -1) {
      field = line
      value = ''
    } else {
      field = line.slice(0, colonIndex)
      value = line.slice(colonIndex + 1)
      if (value.startsWith(' ')) value = value.slice(1)
    }

    switch (field) {
      case 'event':
        this.eventType = value
        break
      case 'data':
        this.dataLines.push(value)
        break
      case 'id':
        if (!value.includes('\0')) this.lastEventId = value
        break
      default:
        break
    }
  }

  private dispatchEvent(): void {
    if (this.dataLines.length === 0) {
      this.eventType = ''
      return
    }
    const event: SseEvent = {
      ...(this.lastEventId !== undefined ? { id: this.lastEventId } : {}),
      event: this.eventType || 'message',
      data: this.dataLines.join('\n'),
    }
    this.eventType = ''
    this.dataLines = []
    this.handlers.onEvent(event)
  }
}
