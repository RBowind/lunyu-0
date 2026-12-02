export type HttpClient = {
  getJson(path: string, signal: AbortSignal): Promise<unknown>;
};

export class HttpError extends Error {
  readonly status: number;

  constructor(status: number) {
    super(`请求失败：HTTP ${String(status)}`);
    this.name = 'HttpError';
    this.status = status;
  }
}

export type CreateHttpClientOptions = {
  baseUrl: string;
  fetchImpl?: typeof fetch;
};

export function createHttpClient({ baseUrl, fetchImpl }: CreateHttpClientOptions): HttpClient {
  const doFetch = fetchImpl ?? globalThis.fetch;

  return {
    async getJson(path, signal) {
      const response = await doFetch(`${baseUrl}${path}`, {
        signal,
        headers: { Accept: 'application/json' },
      });
      if (!response.ok) throw new HttpError(response.status);
      const payload: unknown = await response.json();
      return payload;
    },
  };
}
