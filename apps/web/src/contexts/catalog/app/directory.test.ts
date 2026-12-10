import { describe, expect, it } from 'vitest';
import type { SageDirectory } from '../domain/sage';
import { DirectoryError, loadDirectory, type SageDirectoryPort } from './directory';

const directory: SageDirectory = {
  total: 1,
  sages: [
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
  ],
};

function makePort(result: SageDirectory): SageDirectoryPort & { calls: number } {
  const port = {
    calls: 0,
    loadDirectory() {
      port.calls += 1;
      return Promise.resolve(result);
    },
  };
  return port;
}

describe('取智者目录', () => {
  it('调用端口一次并把目录原样返回', async () => {
    const port = makePort(directory);

    const result = await loadDirectory(port, new AbortController().signal);

    expect(port.calls).toBe(1);
    expect(result.sages[0]?.name).toBe('孔子');
  });

  it('声明总数与条目数不一致时按契约错误拒绝', async () => {
    const port = makePort({ total: 43, sages: directory.sages });

    await expect(loadDirectory(port, new AbortController().signal)).rejects.toMatchObject({
      code: 'invalid-response',
      retryable: false,
    });
  });

  it('端口报错时原样抛出，不吞错', async () => {
    const failure = new DirectoryError('unavailable', '目录暂时取不到');
    const port: SageDirectoryPort = { loadDirectory: () => Promise.reject(failure) };

    await expect(loadDirectory(port, new AbortController().signal)).rejects.toBe(failure);
  });
});
