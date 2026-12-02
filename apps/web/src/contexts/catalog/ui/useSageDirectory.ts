import { useQuery } from '@tanstack/react-query';
import { directoryQueryKey, loadDirectory } from '../app/directory';
import { useSageDirectorySource } from './sageDirectoryProvider';

export function useSageDirectory() {
  const source = useSageDirectorySource();

  // 只有 e2e 夹具会注入上一次名单；此时标记为过期并强制取一次，用来复现「有旧名单的错误态」。
  const seed =
    source.initialDirectory === undefined
      ? {}
      : {
          initialData: source.initialDirectory,
          initialDataUpdatedAt: 0,
          refetchOnMount: 'always' as const,
        };

  return useQuery({
    queryKey: directoryQueryKey,
    queryFn: ({ signal }) => loadDirectory(source.port, signal),
    ...seed,
  });
}
