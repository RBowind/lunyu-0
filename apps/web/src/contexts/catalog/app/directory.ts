import type { SageDirectory } from '../domain/sage';

export const directoryQueryKey = ['catalog', 'sages'] as const;

export type SageDirectoryPort = {
  loadDirectory(signal: AbortSignal): Promise<SageDirectory>;
};

export type DirectoryErrorCode = 'unavailable' | 'invalid-response';

export class DirectoryError extends Error {
  readonly code: DirectoryErrorCode;
  readonly retryable: boolean;

  constructor(code: DirectoryErrorCode, message: string) {
    super(message);
    this.name = 'DirectoryError';
    this.code = code;
    this.retryable = code === 'unavailable';
  }
}

export async function loadDirectory(
  port: SageDirectoryPort,
  signal: AbortSignal,
): Promise<SageDirectory> {
  const directory = await port.loadDirectory(signal);
  if (directory.total !== directory.sages.length) {
    throw new DirectoryError('invalid-response', '目录总数与条目数不一致');
  }
  return directory;
}
