import type { Viewer } from '../domain/viewer';

export type ViewerReader = {
  read(): Viewer;
};
