import { element } from './dom.js';
import { gallery } from './images.js';
import { summary } from './summary.js';
import { inspect } from './inspect.js';
export function present(target, data) {
  const items = [{
    data: data.fused,
    label: '下载合成 PNG',
    name: 'focus.png'
  }, {
    data: data.sources,
    label: '下载来源平面图',
    name: 'sources.png'
  }, {
    data: data.confidence,
    label: '下载置信度图',
    name: 'confidence.png'
  }];
  if (data.evidence) {
    items.push({
      data: data.evidence,
      label: '下载证据状态图（0 缺测 / 1 单层证据不足 / 2 多层可比）',
      name: 'evidence.png'
    });
  }
  const images = gallery(items);
  if (data.masked) {
    const [photo, source] = images.querySelectorAll('img');
    photo.classList.add('transparency');
    source.classList.add('transparency');
  }
  const title = data.masked
    ? `参考层视野 · 像素有效标注 · ${data.width} × ${data.height}`
    : `共同视野 · ${data.width} × ${data.height}`;
  target.replaceChildren(element('h2', title), images, inspect(images, data), summary(data));
}
