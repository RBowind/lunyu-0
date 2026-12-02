const portraitModules = import.meta.glob<string>(
  '../../../../../../design/source/assets/portraits/*.webp',
  { eager: true, query: '?url', import: 'default' },
);

export function resolvePortrait(portraitUrl: string): string | undefined {
  const file = portraitUrl.split('/').pop();
  if (file === undefined || file === '') return undefined;
  return portraitModules[`../../../../../../design/source/assets/portraits/${file}`];
}
