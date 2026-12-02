import { describe, expect, it } from 'vitest';
import { parseSseStream, type RawSseEvent } from './sse';

function streamFromChunks(chunks: readonly string[]): ReadableStream<Uint8Array> {
  const encoder = new TextEncoder();
  return new ReadableStream<Uint8Array>({
    start(controller) {
      for (const chunk of chunks) controller.enqueue(encoder.encode(chunk));
      controller.close();
    },
  });
}

async function collect(chunks: readonly string[]): Promise<RawSseEvent[]> {
  const events: RawSseEvent[] = [];
  for await (const event of parseSseStream(streamFromChunks(chunks))) events.push(event);
  return events;
}

describe('事件流解析', () => {
  it('按空行切帧并还原事件名与数据', async () => {
    const events = await collect([
      'event: ack\ndata: {"roundId":"r1"}\n\n',
      'event: delta\ndata: {"text":"你"}\n\n',
    ]);

    expect(events).toEqual([
      { event: 'ack', data: '{"roundId":"r1"}' },
      { event: 'delta', data: '{"text":"你"}' },
    ]);
  });

  it('跨读取边界被切开的一帧也能还原', async () => {
    const events = await collect([
      'event: ack\nda',
      'ta: {"roundId":"r1"}\n',
      '\nevent: delta\ndata: {"text":"好"}\n\n',
    ]);

    expect(events).toHaveLength(2);
    expect(events[0]).toEqual({ event: 'ack', data: '{"roundId":"r1"}' });
    expect(events[1]).toEqual({ event: 'delta', data: '{"text":"好"}' });
  });

  it('兼容 CRLF、多行 data 与注释行', async () => {
    const events = await collect([
      ': keep-alive\r\nevent: delta\r\ndata: 第一行\r\ndata: 第二行\r\n\r\n',
    ]);

    expect(events).toEqual([{ event: 'delta', data: '第一行\n第二行' }]);
  });

  it('结尾没有空行时仍送出最后一帧', async () => {
    const events = await collect(['event: error\ndata: {"code":"UPSTREAM_FAILED"}']);

    expect(events).toEqual([{ event: 'error', data: '{"code":"UPSTREAM_FAILED"}' }]);
  });
});
