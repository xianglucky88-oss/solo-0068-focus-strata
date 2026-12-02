import { element } from './dom.js';
import { fileLink } from './download.js';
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
  function repeatText(p) {
    if (!p) return '';
    const shots = p.shots ?? p.captures ?? p.frames ?? 1;
    if (shots >= 2) {
      const evidence = typeof p.evidence === 'number' ? p.evidence : (p.repeat_evidence ?? 1);
      return ` · 复拍 ${shots} 张 · 静止证据 ${(100 * evidence).toFixed(0)}%`;
    }
    return ' · 单张采集（无复拍依据）';
  }
  function probe(x, y) {
    if (!source.complete || !confidence.complete || !source.naturalWidth || !confidence.naturalWidth) return;
    const color = '#' + Array.from(pixel(source, x, y).slice(0, 3), value => value.toString(16).padStart(2, '0')).join('');
    const index = planeColors.indexOf(color),
      certainty = pixel(confidence, x, y)[0];
    const plane = data.planes[index];
    out.textContent = `(${x + data.x}, ${y + data.y}) · ${plane?.name ?? '未知平面'} · 置信度 ${(100 * certainty / 255).toFixed(1)}%${repeatText(plane)}`;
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
