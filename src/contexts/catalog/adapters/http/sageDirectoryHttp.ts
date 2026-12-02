import { z } from 'zod';
import { DirectoryError, type SageDirectoryPort } from '../../app/directory';
import type { Sage, SageDirectory } from '../../domain/sage';
import { HttpError, type HttpClient } from '../../../../platform/http';

const sageDtoSchema = z.object({
  id: z.number().int().positive(),
  name: z.string().min(1),
  title: z.string(),
  lifeLabel: z.string(),
  portraitUrl: z.string().min(1),
  welcome: z.string(),
  questions: z.array(z.string()).length(3),
  status: z.enum(['online', 'offline']),
});

const directoryDtoSchema = z.object({
  total: z.number().int().nonnegative(),
  items: z.array(sageDtoSchema),
});

type SageDto = z.infer<typeof sageDtoSchema>;

function toSage(dto: SageDto): Sage {
  return {
    id: dto.id,
    name: dto.name,
    title: dto.title,
    lifeLabel: dto.lifeLabel,
    portraitUrl: dto.portraitUrl,
    welcome: dto.welcome,
    questions: dto.questions,
    status: dto.status,
  };
}

function toDirectoryError(error: unknown): DirectoryError {
  if (error instanceof HttpError) {
    return new DirectoryError('unavailable', `目录接口返回 ${String(error.status)}`);
  }
  return new DirectoryError('unavailable', '目录接口暂时取不到');
}

function isAbortError(error: unknown): boolean {
  return error instanceof DOMException && error.name === 'AbortError';
}

export function createHttpSageDirectory(client: HttpClient): SageDirectoryPort {
  return {
    async loadDirectory(signal: AbortSignal): Promise<SageDirectory> {
      let payload: unknown;
      try {
        payload = await client.getJson('/api/v1/sages', signal);
      } catch (error) {
        if (isAbortError(error)) throw error;
        throw toDirectoryError(error);
      }

      const parsed = directoryDtoSchema.safeParse(payload);
      if (!parsed.success) {
        throw new DirectoryError('invalid-response', '目录响应不符合契约');
      }

      return {
        total: parsed.data.total,
        sages: parsed.data.items.map(toSage),
      };
    },
  };
}
