import { useQuery } from '@tanstack/react-query';
import { directoryQueryKey, loadDirectory } from '../app/directory';
import { useSageDirectoryPort } from './sageDirectoryProvider';

export function useSageDirectory() {
  const port = useSageDirectoryPort();
  return useQuery({
    queryKey: directoryQueryKey,
    queryFn: ({ signal }) => loadDirectory(port, signal),
  });
}
