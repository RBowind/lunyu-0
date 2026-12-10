import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { createHttpClient } from '../../../../platform/http';
import { server } from '../../../../test/server';
import { createHttpSageDirectory } from './sageDirectoryHttp';

const items = [
  {
    id: 3,
    name: '孔子',
    title: '思想家 · 教育家',
    lifeLabel: '前551 — 前479',
    portraitUrl: 'assets/portraits/sage-3.webp',
    welcome: '仁者爱人。',
    questions: ['一', '二', '三'],
    status: 'online',
    seaGroup: 'human_sages',
    characterType: 'human',
  },
];

function createDirectory() {
  return createHttpSageDirectory(createHttpClient({ baseUrl: '' }));
}

describe('智者目录 HTTP 适配器', () => {
  it('解析契约字段并丢弃协议层字段', async () => {
    server.use(
      http.get('*/api/v1/sages', () => HttpResponse.json({ total: 1, items, extra: 'ignored' })),
    );

    const directory = await createDirectory().loadDirectory(new AbortController().signal);

    expect(directory.total).toBe(1);
    expect(directory.sages).toEqual([
      {
        id: 3,
        name: '孔子',
        title: '思想家 · 教育家',
        lifeLabel: '前551 — 前479',
        portraitUrl: 'assets/portraits/sage-3.webp',
        welcome: '仁者爱人。',
        questions: ['一', '二', '三'],
        status: 'online',
        seaGroup: 'human_sages',
        characterType: 'human',
      },
    ]);
  });

  it('缺少九组字段时回退到濠梁圣哲与人类智者', async () => {
    const legacyItem = {
      id: 3,
      name: '孔子',
      title: '思想家 · 教育家',
      lifeLabel: '前551 — 前479',
      portraitUrl: 'assets/portraits/sage-3.webp',
      welcome: '仁者爱人。',
      questions: ['一', '二', '三'],
      status: 'online',
    };
    server.use(
      http.get('*/api/v1/sages', () => HttpResponse.json({ total: 1, items: [legacyItem] })),
    );

    const directory = await createDirectory().loadDirectory(new AbortController().signal);

    expect(directory.sages[0]).toMatchObject({
      seaGroup: 'human_sages',
      characterType: 'human',
    });
  });

  it('缺少契约字段时判为响应不符合契约', async () => {
    server.use(
      http.get('*/api/v1/sages', () =>
        HttpResponse.json({ total: 1, items: [{ ...items[0], lifeLabel: undefined }] }),
      ),
    );

    await expect(
      createDirectory().loadDirectory(new AbortController().signal),
    ).rejects.toMatchObject({ code: 'invalid-response', retryable: false });
  });

  it('服务端 503 时判为暂时取不到，可重试', async () => {
    server.use(
      http.get('*/api/v1/sages', () =>
        HttpResponse.json({ code: 'SERVICE_UNAVAILABLE' }, { status: 503 }),
      ),
    );

    await expect(
      createDirectory().loadDirectory(new AbortController().signal),
    ).rejects.toMatchObject({ code: 'unavailable', retryable: true });
  });

  it('网络失败时判为暂时取不到，不把异常透给界面', async () => {
    server.use(http.get('*/api/v1/sages', () => HttpResponse.error()));

    await expect(
      createDirectory().loadDirectory(new AbortController().signal),
    ).rejects.toMatchObject({ code: 'unavailable', retryable: true });
  });
});
