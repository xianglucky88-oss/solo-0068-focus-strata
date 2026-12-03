import { element } from './dom.js';
import { planeColors } from './summary.js';
export function inspect(gallery, data) {
  const hint = data.masked
    ? '点击合成图查看参考帧坐标、有效候选、来源与置信度；棋盘格透明处为所有焦层均缺测'
    : '点击合成图查看参考帧坐标、来源和置信度';
  const out = element('p', hint);
  const [photo, source, confidence, evidenceImg] = gallery.querySelectorAll('img');
  const canvas = element('canvas');
  canvas.width = data.width;
  canvas.height = data.height;
  const ctx = canvas.getContext('2d', {
    willReadFrequently: true
  });
  photo.style.cursor = 'crosshair';
  photo.tabIndex = 0;
  function pixel(img, x, y) {
    ctx.clearRect(0, 0, canvas.width, canvas.height);
    ctx.drawImage(img, 0, 0);
    return ctx.getImageData(x, y, 1, 1).data;
  }
  function probe(x, y) {
    if (!source.complete || !confidence.complete || !source.naturalWidth || !confidence.naturalWidth) return;
    const src = pixel(source, x, y);
    const certainty = pixel(confidence, x, y)[0];
    const evidence = evidenceImg && evidenceImg.complete && evidenceImg.naturalWidth
      ? pixel(evidenceImg, x, y)[0]
      : 2;
    const coord = `(${x + data.x}, ${y + data.y})`;
    out.classList.toggle('inspect-missing', src[3] < 128 || evidence === 0);
    if (src[3] < 128 || evidence === 0) {
      out.textContent = `${coord} · 缺测：所有焦层在该位置都没有有效像素；合成图与来源图透明，来源计数已跳过该点`;
      return;
    }
    const color = '#' + Array.from(src.slice(0, 3), value => value.toString(16).padStart(2, '0')).join('');
    const index = planeColors.indexOf(color);
    const name = data.planes[index]?.name ?? '未知平面';
    const confidenceText = `置信度 ${(100 * certainty / 255).toFixed(1)}%`;
    if (data.masked && evidence === 1) {
      out.textContent = `${coord} · ${name} · 仅该层有效，直接取该层颜色；证据不足（${confidenceText}）`;
      return;
    }
    out.textContent = `${coord} · ${name} · ${confidenceText}${data.masked ? ' · 多层有效候选择优/加权' : ''}`;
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
