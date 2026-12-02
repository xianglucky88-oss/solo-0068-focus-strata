import { element } from './dom.js';
import { gallery } from './images.js';
import { summary } from './summary.js';
import { inspect } from './inspect.js';
export function present(target, data, input) {
  const gray = input.channel === 'gray16';
  const images = gallery([{
    data: data.fused,
    label: gray ? '下载合成 PNG · 16 位灰度码值' : '下载合成 PNG',
    name: gray ? 'dark-field-gray16.png' : 'focus.png'
  }, {
    data: data.sources,
    label: '下载来源平面图',
    name: 'sources.png'
  }, {
    data: data.confidence,
    label: '下载置信度图',
    name: 'confidence.png'
  }]);
  target.replaceChildren(element('h2', `共同视野 · ${data.width} × ${data.height}`), images, inspect(images, data), summary(data));
}
