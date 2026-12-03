import { mkdir, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import type { Page } from '@playwright/test';

const testDir = path.dirname(fileURLToPath(import.meta.url));
const artifactsDir = path.join(testDir, '..', 'artifacts');

export type A11yFinding = {
  readonly rule: 'contrast' | 'touch' | 'overlap' | 'name' | 'focus' | 'focus-clip';
  readonly target: string;
  readonly detail: string;
};

export type ScreenAudit = {
  readonly label: string;
  readonly textChecked: number;
  readonly minContrast: number;
  readonly minContrastTarget: string;
  readonly touchChecked: number;
  readonly findings: readonly A11yFinding[];
};

export type FocusAudit = {
  readonly checked: number;
  readonly findings: readonly A11yFinding[];
};

/**
 * 对比度、热区、热区重叠三项在页面里算，避免把渲染后的样式再抄一遍。
 * 颜色统一用 canvas 归一（color-mix 在计算样式里是 color(srgb ...)）。
 */
export async function auditScreen(page: Page, label: string): Promise<ScreenAudit> {
  return page.evaluate((screenLabel) => {
    type Finding = {
      rule: 'contrast' | 'touch' | 'overlap' | 'name';
      target: string;
      detail: string;
    };

    function describeElement(element: Element): string {
      const tag = element.tagName.toLowerCase();
      const className =
        typeof element.className === 'string' && element.className.trim() !== ''
          ? '.' + element.className.trim().split(/\s+/).join('.')
          : '';
      const text = (element.textContent ?? '').trim().replace(/\s+/g, ' ').slice(0, 28);
      return tag + className + (text === '' ? '' : '「' + text + '」');
    }

    // 可访问名按最常见的三种来源取：aria-label、aria-labelledby、可见文字。
    // 表单控件没有标签就是没有可访问名，不在这里补 placeholder（placeholder 不是名字）。
    function accessibleName(element: Element): string {
      const ariaLabel = element.getAttribute('aria-label');
      if (ariaLabel !== null && ariaLabel.trim() !== '') return ariaLabel.trim();
      const labelledBy = element.getAttribute('aria-labelledby');
      if (labelledBy !== null && labelledBy.trim() !== '') {
        const text = labelledBy
          .split(/\s+/)
          .map((id) => document.getElementById(id)?.textContent ?? '')
          .join(' ')
          .trim();
        if (text !== '') return text;
      }
      const tag = element.tagName.toLowerCase();
      if (tag === 'input' || tag === 'textarea' || tag === 'select') return '';
      return (element.textContent ?? '').trim().replace(/\s+/g, ' ');
    }

    // 控件类型按角色算：输入框与按钮同名时读屏用户分不清该写字还是该按下去。
    function controlKind(element: Element): string {
      const role = element.getAttribute('role');
      if (role !== null && role !== '') return role;
      const tag = element.tagName.toLowerCase();
      if (tag === 'a') return 'link';
      if (tag === 'button') return 'button';
      if (tag === 'textarea') return 'textbox';
      if (tag === 'select') return 'combobox';
      if (tag === 'input') {
        const type = (element.getAttribute('type') ?? 'text').toLowerCase();
        if (type === 'radio') return 'radio';
        if (type === 'checkbox') return 'checkbox';
        if (type === 'button' || type === 'submit' || type === 'reset') return 'button';
        return 'textbox';
      }
      return tag;
    }

    const canvas = document.createElement('canvas');
    canvas.width = 1;
    canvas.height = 1;
    const context = canvas.getContext('2d', { willReadFrequently: true });
    if (context === null) throw new Error('canvas 不可用');
    const ctx: CanvasRenderingContext2D = context;

    function parseColor(value: string): [number, number, number, number] {
      if (value === '' || value === 'transparent') return [0, 0, 0, 0];
      const match = value.match(
        /^rgba?\(\s*([\d.]+)[,\s]+([\d.]+)[,\s]+([\d.]+)(?:[,\s/]+([\d.]+%?))?\s*\)$/,
      );
      if (match !== null) {
        const alpha =
          match[4] === undefined
            ? 1
            : match[4].endsWith('%')
              ? Number(match[4].slice(0, -1)) / 100
              : Number(match[4]);
        return [Number(match[1]), Number(match[2]), Number(match[3]), alpha];
      }
      ctx.clearRect(0, 0, 1, 1);
      ctx.fillStyle = '#000000';
      ctx.fillStyle = value;
      ctx.fillRect(0, 0, 1, 1);
      const data = ctx.getImageData(0, 0, 1, 1).data;
      return [data[0] ?? 0, data[1] ?? 0, data[2] ?? 0, (data[3] ?? 0) / 255];
    }

    function over(
      source: [number, number, number, number],
      backdrop: [number, number, number, number],
    ): [number, number, number, number] {
      const alpha = source[3] + backdrop[3] * (1 - source[3]);
      if (alpha === 0) return [0, 0, 0, 0];
      return [
        (source[0] * source[3] + backdrop[0] * backdrop[3] * (1 - source[3])) / alpha,
        (source[1] * source[3] + backdrop[1] * backdrop[3] * (1 - source[3])) / alpha,
        (source[2] * source[3] + backdrop[2] * backdrop[3] * (1 - source[3])) / alpha,
        alpha,
      ];
    }

    function luminance(color: readonly [number, number, number, number]): number {
      const channels = [color[0] / 255, color[1] / 255, color[2] / 255].map((value) =>
        value <= 0.03928 ? value / 12.92 : Math.pow((value + 0.055) / 1.055, 2.4),
      );
      return (
        0.2126 * (channels[0] ?? 0) + 0.7152 * (channels[1] ?? 0) + 0.0722 * (channels[2] ?? 0)
      );
    }

    function ratio(
      foreground: readonly [number, number, number, number],
      background: readonly [number, number, number, number],
    ): number {
      const one = luminance(foreground);
      const two = luminance(background);
      const high = Math.max(one, two);
      const low = Math.min(one, two);
      return (high + 0.05) / (low + 0.05);
    }

    function gradientStops(value: string): [number, number, number, number][] {
      const matches = value.match(/(?:rgba?\([^)]*\)|color\([^)]*\)|#[0-9a-fA-F]{3,8})/g);
      if (matches === null) return [];
      return matches.map((item) => parseColor(item)).filter((item) => item[3] > 0);
    }

    type Background = {
      readonly color: [number, number, number, number];
      readonly stops: readonly [number, number, number, number][];
    };

    function backgroundOf(element: Element): Background {
      const chain: Element[] = [];
      let node: Element | null = element;
      while (node !== null) {
        chain.push(node);
        node = node.parentElement;
      }
      chain.reverse();
      let color: [number, number, number, number] = [255, 255, 255, 1];
      let stops: [number, number, number, number][] = [];
      for (const item of chain) {
        const style = getComputedStyle(item);
        const own = parseColor(style.backgroundColor);
        if (own[3] > 0) color = over(own, color);
        if (style.backgroundImage !== 'none') {
          const found = gradientStops(style.backgroundImage);
          if (found.length > 0) stops = found.map((stop) => over(stop, color));
        }
      }
      return { color, stops };
    }

    function effectiveOpacity(element: Element): number {
      let opacity = 1;
      let node: Element | null = element;
      while (node !== null) {
        opacity *= Number(getComputedStyle(node).opacity);
        node = node.parentElement;
      }
      return opacity;
    }

    const findings: Finding[] = [];
    const textElements = Array.from(document.querySelectorAll('body *'));
    let textChecked = 0;
    let minContrast = Number.POSITIVE_INFINITY;
    let minContrastTarget = '';

    for (const element of textElements) {
      const style = getComputedStyle(element);
      if (style.display === 'none' || style.visibility === 'hidden') continue;
      if (style.clip !== 'auto' || style.clipPath !== 'none') continue;
      const rect = element.getBoundingClientRect();
      if (rect.width === 0 || rect.height === 0) continue;
      if (element.closest('[disabled], [aria-disabled="true"], .is-stale') !== null) continue;

      const directText = Array.from(element.childNodes)
        .filter((node) => node.nodeType === Node.TEXT_NODE)
        .map((node) => node.textContent ?? '')
        .join('')
        .trim();
      let label = directText;
      let colorValue = style.color;
      if (label === '') {
        const field = element as HTMLInputElement | HTMLTextAreaElement;
        if (element.tagName !== 'INPUT' && element.tagName !== 'TEXTAREA') continue;
        if ((field.value ?? '') !== '') continue;
        const placeholder = element.getAttribute('placeholder');
        if (placeholder === null || placeholder === '') continue;
        label = placeholder;
        colorValue = getComputedStyle(element, '::placeholder').color;
      }
      if (label === '') continue;

      const background = backgroundOf(element);
      const opacity = effectiveOpacity(element);
      const foreground = parseColor(colorValue);
      const alpha = foreground[3] * opacity;
      const textColor: [number, number, number, number] = [
        foreground[0],
        foreground[1],
        foreground[2],
        alpha,
      ];
      const size = Number.parseFloat(style.fontSize);
      const weight = Number.parseInt(style.fontWeight, 10);
      const large = size >= 24 || (size >= 18.66 && weight >= 700);
      const threshold = large ? 3 : 4.5;
      const backgrounds = background.stops.length > 0 ? background.stops : [background.color];
      let worst = Number.POSITIVE_INFINITY;
      for (const backdrop of backgrounds) {
        const composited = over(textColor, backdrop);
        worst = Math.min(worst, ratio(composited, backdrop));
      }
      textChecked += 1;
      if (worst < minContrast) {
        minContrast = worst;
        minContrastTarget = describeElement(element);
      }
      if (worst < threshold) {
        findings.push({
          rule: 'contrast',
          target: describeElement(element),
          detail:
            '对比度 ' +
            worst.toFixed(2) +
            ':1，低于 ' +
            String(threshold) +
            ':1（' +
            (large ? '大字' : '正文') +
            '，' +
            style.fontSize +
            '，' +
            label.slice(0, 16) +
            '）',
        });
      }
    }

    const interactive = Array.from(
      document.querySelectorAll(
        'a[href], button, input, textarea, select, [role="button"], [role="radio"], [tabindex]:not([tabindex="-1"])',
      ),
    );
    let touchChecked = 0;
    const targets: { element: Element; rect: DOMRect }[] = [];
    for (const element of interactive) {
      const style = getComputedStyle(element);
      if (style.display === 'none' || style.visibility === 'hidden') continue;
      if (element.matches('[disabled], [aria-disabled="true"]')) continue;
      if (element.getAttribute('type') === 'hidden') continue;
      const rect = element.getBoundingClientRect();
      if (rect.width === 0 || rect.height === 0) continue;
      touchChecked += 1;
      targets.push({ element, rect });
      if (rect.width < 43.5 || rect.height < 43.5) {
        findings.push({
          rule: 'touch',
          target: describeElement(element),
          detail: '热区 ' + rect.width.toFixed(1) + '×' + rect.height.toFixed(1) + '，小于 44×44',
        });
      }
    }

    for (let left = 0; left < targets.length; left += 1) {
      for (let right = left + 1; right < targets.length; right += 1) {
        const a = targets[left];
        const b = targets[right];
        if (a === undefined || b === undefined) continue;
        if (a.element.contains(b.element) || b.element.contains(a.element)) continue;
        // 浮层打开时底下的页面仍在 DOM 里，几何会重叠；只比同一层（同一 dialog 或都在页面）的热区。
        if (a.element.closest('dialog[open]') !== b.element.closest('dialog[open]')) continue;
        const width = Math.min(a.rect.right, b.rect.right) - Math.max(a.rect.left, b.rect.left);
        const height = Math.min(a.rect.bottom, b.rect.bottom) - Math.max(a.rect.top, b.rect.top);
        if (width > 1 && height > 1) {
          findings.push({
            rule: 'overlap',
            target: describeElement(a.element) + ' × ' + describeElement(b.element),
            detail: '热区重叠 ' + width.toFixed(1) + '×' + height.toFixed(1),
          });
        }
      }
    }

    // 不同类型控件不得同名：输入框与发送按钮都叫「发送」是这次审查的 S-8/S-13。
    const kindsByName = new Map<string, Set<string>>();
    for (const element of interactive) {
      const style = getComputedStyle(element);
      if (style.display === 'none' || style.visibility === 'hidden') continue;
      if (element.matches('[disabled], [aria-disabled="true"]')) continue;
      if (element.getAttribute('type') === 'hidden') continue;
      const rect = element.getBoundingClientRect();
      if (rect.width === 0 || rect.height === 0) continue;
      const name = accessibleName(element);
      if (name === '') continue;
      const kinds = kindsByName.get(name) ?? new Set<string>();
      kinds.add(controlKind(element));
      kindsByName.set(name, kinds);
    }
    for (const [name, kinds] of kindsByName) {
      if (kinds.size < 2) continue;
      findings.push({
        rule: 'name',
        target: '「' + name + '」',
        detail: '不同类型控件同名：' + [...kinds].join('、'),
      });
    }

    return {
      label: screenLabel,
      textChecked,
      minContrast: Number.isFinite(minContrast) ? Math.round(minContrast * 100) / 100 : 0,
      minContrastTarget,
      touchChecked,
      findings,
    };
  }, label);
}

/** 用键盘 Tab 逐站检查焦点环：宽度、对比度、是否被裁切。 */
export async function auditFocus(page: Page): Promise<FocusAudit> {
  const findings: A11yFinding[] = [];
  const seen = new Set<string>();
  const total = await page.evaluate(
    () =>
      document.querySelectorAll(
        'a[href], button, input, textarea, select, [role="button"], [role="radio"], [tabindex]:not([tabindex="-1"])',
      ).length,
  );
  await page.evaluate(() => {
    (document.activeElement as HTMLElement | null)?.blur();
  });

  let checked = 0;
  for (let step = 0; step < total + 4; step += 1) {
    await page.keyboard.press('Tab');
    const ring = await page.evaluate(() => {
      const element = document.activeElement;
      if (!(element instanceof HTMLElement)) return null;
      if (element === document.body) return null;
      const style = getComputedStyle(element);
      const rect = element.getBoundingClientRect();
      const offset = Number.parseFloat(style.outlineOffset) || 0;
      const width = Number.parseFloat(style.outlineWidth) || 0;
      const classNames = typeof element.className === 'string' ? element.className : '';
      const key =
        element.tagName +
        '|' +
        classNames +
        '|' +
        String(Math.round(rect.left)) +
        '|' +
        String(Math.round(rect.top)) +
        '|' +
        (element.textContent ?? '').trim().slice(0, 20);
      const ringRect = {
        left: rect.left - offset - width,
        right: rect.right + offset + width,
        top: rect.top - offset - width,
        bottom: rect.bottom + offset + width,
      };
      const clip: string[] = [];
      const elementInside = (box: DOMRect): boolean =>
        rect.top >= box.top - 0.5 &&
        rect.bottom <= box.bottom + 0.5 &&
        rect.left >= box.left - 0.5 &&
        rect.right <= box.right + 0.5;
      const insideViewport = elementInside(
        new DOMRect(0, 0, window.innerWidth, window.innerHeight),
      );
      let node = element.parentElement;
      while (node !== null) {
        const nodeStyle = getComputedStyle(node);
        if (
          insideViewport &&
          elementInside(node.getBoundingClientRect()) &&
          (nodeStyle.overflowX !== 'visible' || nodeStyle.overflowY !== 'visible')
        ) {
          const box = node.getBoundingClientRect();
          if (
            ringRect.left < box.left - 0.5 ||
            ringRect.right > box.right + 0.5 ||
            ringRect.top < box.top - 0.5 ||
            ringRect.bottom > box.bottom + 0.5
          ) {
            clip.push(
              node.tagName.toLowerCase() +
                '.' +
                (typeof node.className === 'string' ? node.className : ''),
            );
          }
        }
        node = node.parentElement;
      }
      const parse = (value: string): [number, number, number, number] => {
        if (value === '' || value === 'transparent') return [0, 0, 0, 0];
        const match = value.match(
          /^rgba?\(\s*([\d.]+)[,\s]+([\d.]+)[,\s]+([\d.]+)(?:[,\s/]+([\d.]+))?\s*\)$/,
        );
        if (match === null) return [255, 255, 255, 1];
        return [
          Number(match[1]),
          Number(match[2]),
          Number(match[3]),
          match[4] === undefined ? 1 : Number(match[4]),
        ];
      };
      const composite = (
        source: [number, number, number, number],
        backdrop: [number, number, number, number],
      ): [number, number, number, number] => {
        const alpha = source[3] + backdrop[3] * (1 - source[3]);
        if (alpha === 0) return [0, 0, 0, 0];
        return [
          (source[0] * source[3] + backdrop[0] * backdrop[3] * (1 - source[3])) / alpha,
          (source[1] * source[3] + backdrop[1] * backdrop[3] * (1 - source[3])) / alpha,
          (source[2] * source[3] + backdrop[2] * backdrop[3] * (1 - source[3])) / alpha,
          alpha,
        ];
      };
      const chain: Element[] = [];
      let backdropNode: Element | null = element;
      while (backdropNode !== null) {
        chain.push(backdropNode);
        backdropNode = backdropNode.parentElement;
      }
      chain.reverse();
      let backdrop: [number, number, number, number] = [255, 255, 255, 1];
      for (const item of chain) {
        const own = parse(getComputedStyle(item).backgroundColor);
        if (own[3] > 0) backdrop = composite(own, backdrop);
      }
      const luminance = (color: readonly number[]): number => {
        const channels = [color[0] ?? 0, color[1] ?? 0, color[2] ?? 0].map((value) =>
          value <= 0.03928 ? value / 12.92 : Math.pow((value + 0.055) / 1.055, 2.4),
        );
        return (
          0.2126 * (channels[0] ?? 0) + 0.7152 * (channels[1] ?? 0) + 0.0722 * (channels[2] ?? 0)
        );
      };
      const contrast = (a: readonly number[], b: readonly number[]): number => {
        const one = luminance(a);
        const two = luminance(b);
        const high = Math.max(one, two);
        const low = Math.min(one, two);
        return (high + 0.05) / (low + 0.05);
      };
      const outline = parse(style.outlineColor);
      const contrastValue = contrast(outline, backdrop);
      const visible = element.matches(':focus-visible');
      return {
        key,
        tag:
          element.tagName.toLowerCase() +
          (classNames === '' ? '' : '.' + classNames.trim().split(/\s+/).join('.')),
        text: (element.textContent ?? '').trim().replace(/\s+/g, ' ').slice(0, 24),
        width,
        style: style.outlineStyle,
        offset,
        contrast: Math.round(contrastValue * 100) / 100,
        visible,
        clip,
        insideViewport:
          !insideViewport ||
          (ringRect.left >= -0.5 &&
            ringRect.top >= -0.5 &&
            ringRect.right <= window.innerWidth + 0.5 &&
            ringRect.bottom <= window.innerHeight + 0.5),
      };
    });
    if (ring === null) continue;
    if (seen.has(ring.key)) break;
    seen.add(ring.key);
    checked += 1;
    const target = ring.tag + (ring.text === '' ? '' : '「' + ring.text + '」');
    if (!ring.visible) {
      findings.push({ rule: 'focus', target, detail: '键盘聚焦后没有 :focus-visible' });
    }
    if (ring.style === 'none' || ring.width < 2) {
      findings.push({
        rule: 'focus',
        target,
        detail: '焦点环 ' + ring.width + 'px ' + ring.style + '，小于 2px',
      });
    }
    if (ring.contrast < 3) {
      findings.push({
        rule: 'focus',
        target,
        detail: '焦点环与相邻背景对比度 ' + ring.contrast + ':1，低于 3:1',
      });
    }
    if (!ring.insideViewport) {
      findings.push({ rule: 'focus-clip', target, detail: '焦点环超出视口' });
    }
    if (ring.clip.length > 0) {
      findings.push({
        rule: 'focus-clip',
        target,
        detail: '焦点环被裁切：' + ring.clip.join('、'),
      });
    }
  }

  return { checked, findings };
}

export async function writeA11yEvidence(
  name: string,
  screens: readonly ScreenAudit[],
  focuses: readonly FocusAudit[],
): Promise<void> {
  await mkdir(artifactsDir, { recursive: true });
  await writeFile(
    path.join(artifactsDir, 'a11y-' + name + '.json'),
    JSON.stringify({ screens, focuses }, null, 2),
  );
}
