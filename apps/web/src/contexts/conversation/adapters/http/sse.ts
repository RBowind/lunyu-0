export type RawSseEvent = {
  readonly event: string;
  readonly data: string;
};

function parseFrame(frame: string): RawSseEvent | null {
  let event = 'message';
  const data: string[] = [];
  for (const line of frame.split('\n')) {
    if (line === '' || line.startsWith(':')) continue;
    if (line.startsWith('event:')) {
      event = line.slice('event:'.length).trim();
      continue;
    }
    if (line.startsWith('data:')) {
      data.push(line.slice('data:'.length).replace(/^ /, ''));
    }
  }
  if (data.length === 0) return null;
  return { event, data: data.join('\n') };
}

export async function* parseSseStream(
  body: ReadableStream<Uint8Array>,
): AsyncGenerator<RawSseEvent> {
  const reader = body.getReader();
  const decoder = new TextDecoder();
  let buffer = '';
  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) break;
      buffer += decoder.decode(value, { stream: true }).replaceAll('\r\n', '\n');
      let separator = buffer.indexOf('\n\n');
      while (separator !== -1) {
        const frame = buffer.slice(0, separator);
        buffer = buffer.slice(separator + 2);
        const event = parseFrame(frame);
        if (event !== null) yield event;
        separator = buffer.indexOf('\n\n');
      }
    }
    buffer += decoder.decode().replaceAll('\r\n', '\n');
    const remaining = parseFrame(buffer);
    if (remaining !== null) yield remaining;
  } finally {
    reader.releaseLock();
  }
}
