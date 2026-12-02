import { el } from './gap-dom.js';

const OVERLAY = {
  line: '#7ee0ff',
  bottom: '#ffd166',
  reference: '#9dff9d',
};

// inspector 把判定所用原片与片内取样框画回图像，保证结论可点回原始证据。
export function inspector(request, report) {
  const box = el('div');
  box.id = 'inspector';
  box.append(el('p', '点击格号或“查看证据”，在此回看原片与片内取样位置。'));
  const cache = new Map();

  function frameSource(sessionName, frameName) {
    const session = [request.baseline, request.rescan].find(s => s.name === sessionName);
    const frame = session && session.frames.find(f => f.name === frameName);
    return frame ? `data:image/png;base64,${frame.png}` : null;
  }

  function loadImage(src) {
    if (cache.has(src)) return cache.get(src);
    const promise = new Promise((resolve, reject) => {
      const img = new Image();
      img.onload = () => resolve(img);
      img.onerror = reject;
      img.src = src;
    });
    cache.set(src, promise);
    return promise;
  }

  async function show(sessionName, cell) {
    if (!cell.evidence) return;
    const src = frameSource(sessionName, cell.evidence.frame);
    if (!src) return;
    const img = await loadImage(src);
    box.replaceChildren();
    const title = el('h3', `${sessionName} · 第 ${cell.index} 格 · ${cell.evidence.frame}`);
    const canvas = document.createElement('canvas');
    canvas.width = img.naturalWidth;
    canvas.height = img.naturalHeight;
    const ctx = canvas.getContext('2d');
    ctx.drawImage(img, 0, 0);
    drawBox(ctx, cell.evidence.line_box, OVERLAY.line);
    drawBox(ctx, cell.evidence.bottom_box, OVERLAY.bottom);
    drawBox(ctx, cell.evidence.reference_box, OVERLAY.reference);
    const legend = el('p',
      legendItem(OVERLAY.line, '刻线取样框'),
      el('span', '   '),
      legendItem(OVERLAY.bottom, '底面取样框'),
      el('span', '   '),
      legendItem(OVERLAY.reference, '同平面参考细纹框'),
    );
    legend.className = 'legend';
    const kv = el('dl');
    kv.className = 'kv';
    const rows = [
      ['相对对比度', cell.evidence.relative_contrast],
      ['参考细纹对比度', cell.evidence.reference_contrast],
      ['刻线读数', cell.evidence.line_reading],
      ['底面读数', cell.evidence.bottom_reading],
      ['参考细纹读数', cell.evidence.reference_reading],
      ['格实体范围', `${cell.from} – ${cell.to}`],
    ];
    for (const [k, v] of rows) {
      kv.append(el('dt', k), el('dd', String(v)));
    }
    const wrap = el('div', canvas);
    wrap.className = 'frame-view';
    box.append(title, wrap, legend, kv);
  }

  return { box, show };
}

function legendItem(color, text) {
  const item = el('span');
  const dot = el('i');
  dot.style.background = color;
  item.append(dot, document.createTextNode(text));
  return item;
}

function drawBox(ctx, rect, color) {
  if (!rect) return;
  ctx.save();
  ctx.strokeStyle = color;
  ctx.lineWidth = Math.max(1, Math.round(Math.min(ctx.canvas.width, ctx.canvas.height) / 240));
  ctx.strokeRect(rect.x + 0.5, rect.y + 0.5, rect.width - 1, rect.height - 1);
  ctx.restore();
}
