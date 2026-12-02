import { mkdir, readFile, writeFile } from 'node:fs/promises';
import path from 'node:path';
import pixelmatch from 'pixelmatch';
import { PNG } from 'pngjs';

export type CompareResult = {
  readonly width: number;
  readonly height: number;
  readonly mismatchedPixels: number;
  readonly totalPixels: number;
  readonly ratio: number;
};

async function readPng(filePath: string): Promise<PNG> {
  return PNG.sync.read(await readFile(filePath));
}

function crop(source: PNG, inset: number): PNG {
  const width = source.width - inset * 2;
  const height = source.height - inset * 2;
  const cropped = new PNG({ width, height });
  for (let y = 0; y < height; y += 1) {
    for (let x = 0; x < width; x += 1) {
      const sourceIndex = ((y + inset) * source.width + (x + inset)) * 4;
      const targetIndex = (y * width + x) * 4;
      cropped.data[targetIndex] = source.data[sourceIndex] ?? 0;
      cropped.data[targetIndex + 1] = source.data[sourceIndex + 1] ?? 0;
      cropped.data[targetIndex + 2] = source.data[sourceIndex + 2] ?? 0;
      cropped.data[targetIndex + 3] = source.data[sourceIndex + 3] ?? 0;
    }
  }
  return cropped;
}

function writeDiff(actual: PNG, expected: PNG): { diff: PNG; mismatchedPixels: number } {
  const diff = new PNG({ width: actual.width, height: actual.height });
  const mismatchedPixels = pixelmatch(
    actual.data,
    expected.data,
    diff.data,
    actual.width,
    actual.height,
    { threshold: 0.1, includeAA: true, diffColor: [230, 0, 18] },
  );
  return { diff, mismatchedPixels };
}

export async function compareToBaseline(
  actualPath: string,
  baselinePath: string,
  diffPath: string,
): Promise<CompareResult> {
  const [actual, baseline] = await Promise.all([readPng(actualPath), readPng(baselinePath)]);
  if (actual.width !== baseline.width || actual.height !== baseline.height) {
    throw new Error(
      `截图尺寸不一致：实际 ${String(actual.width)}×${String(actual.height)}，基准 ${String(baseline.width)}×${String(baseline.height)}`,
    );
  }
  const { diff, mismatchedPixels } = writeDiff(actual, baseline);
  await mkdir(path.dirname(diffPath), { recursive: true });
  await writeFile(diffPath, PNG.sync.write(diff));
  return {
    width: actual.width,
    height: actual.height,
    mismatchedPixels,
    totalPixels: actual.width * actual.height,
    ratio: mismatchedPixels / (actual.width * actual.height),
  };
}

/**
 * 基准图拍的是 390×844 设计画布，含 1px 画布边框，应用内容因此只有 388×842。
 * 去掉这层画布边框后按同一内容盒比较，剩下的差异才属于渲染本身。
 */
export async function compareToDesignCanvas(
  actualPath: string,
  baselinePath: string,
  diffPath: string,
  frameInsetPx: number,
): Promise<CompareResult> {
  const [actual, baseline] = await Promise.all([readPng(actualPath), readPng(baselinePath)]);
  const expected = crop(baseline, frameInsetPx);
  if (actual.width !== expected.width || actual.height !== expected.height) {
    throw new Error(
      `内容盒尺寸不一致：实际 ${String(actual.width)}×${String(actual.height)}，基准 ${String(expected.width)}×${String(expected.height)}`,
    );
  }
  const { diff, mismatchedPixels } = writeDiff(actual, expected);
  await mkdir(path.dirname(diffPath), { recursive: true });
  await writeFile(diffPath, PNG.sync.write(diff));
  return {
    width: actual.width,
    height: actual.height,
    mismatchedPixels,
    totalPixels: actual.width * actual.height,
    ratio: mismatchedPixels / (actual.width * actual.height),
  };
}
