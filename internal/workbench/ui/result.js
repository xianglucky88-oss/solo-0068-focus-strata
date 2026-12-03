import { element } from './dom.js';
import { gallery } from './images.js';
import { summary } from './summary.js';
import { inspect } from './inspect.js';
import { measurementPanel } from './measurement.js';
export function present(target, data) {
  const images = gallery([{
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
  }]);
  const nodes = [element('h2', `共同视野 · ${data.width} × ${data.height}`), images, inspect(images, data), summary(data)];
  if (data.measurement) {
    nodes.push(measurementPanel(data));
  }
  target.replaceChildren(...nodes);
}
