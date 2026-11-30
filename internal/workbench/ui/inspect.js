import { element } from './dom.js';
import { planeColors } from './summary.js';
export function inspect(gallery, data) {
  const out = element('p', '点击合成图查看参考帧坐标、来源和置信度');
  const [photo, source, confidence] = gallery.querySelectorAll('img');
  const canvas = element('canvas');
  canvas.width = data.width;
  canvas.height = data.height;
  const ctx = canvas.getContext('2d', {
    willReadFrequently: true
  });
  photo.style.cursor = 'crosshair';
  photo.tabIndex = 0;
  function pixel(img, x, y) {
    ctx.drawImage(img, 0, 0);
    return ctx.getImageData(x, y, 1, 1).data;
  }
  function probe(x, y) {
    if (!source.complete || !confidence.complete || !source.naturalWidth || !confidence.naturalWidth) return;
    const color = '#' + Array.from(pixel(source, x, y).slice(0, 3), value => value.toString(16).padStart(2, '0')).join('');
    const index = planeColors.indexOf(color),
      certainty = pixel(confidence, x, y)[0];
    out.textContent = `(${x + data.x}, ${y + data.y}) · ${data.planes[index]?.name ?? '未知平面'} · 置信度 ${(100 * certainty / 255).toFixed(1)}%`;
  }
  photo.addEventListener('click', event => {
    const rect = photo.getBoundingClientRect();
    probe(Math.min(data.width - 1, Math.floor((event.clientX - rect.left) * data.width / rect.width)), Math.min(data.height - 1, Math.floor((event.clientY - rect.top) * data.height / rect.height)));
  });
  photo.addEventListener('keydown', event => {
    if (event.key === 'Enter') probe(Math.floor(data.width / 2), Math.floor(data.height / 2));
  });
  return out;
}
