import { get, calibrate } from './http.js';
import { element } from './dom.js';
import { gallery } from './images.js';
import { table } from './table.js';
import { download } from './download.js';
import { status } from './status.js';

const byId = id => document.getElementById(id);
const message = status(byId('calib-status'));
const target = byId('calib-result');
const textarea = byId('calib-request');
let output;

const channelNames = ['红', '绿', '蓝'];

function layerName(data, index) {
  // 来源层图中 0 表示不可测/未定，1 起为合格层序号。
  if (index <= 0) return index === 0 ? '不可测' : '未知';
  const qualified = data.layers.filter(layer => layer.qualified);
  return qualified[index - 1]?.name ?? `合格层 ${index}`;
}

async function loadImage(src) {
  const img = element('img');
  await new Promise((resolve, reject) => {
    img.onload = resolve;
    img.onerror = reject;
    img.src = src;
  });
  return img;
}

function probeInspector(data, images) {
  const out = element('p', '点击校准图查询每个通道是否可测，以及读数实际来自哪一层');
  const canvas = element('canvas');
  canvas.width = data.width;
  canvas.height = data.height;
  const ctx = canvas.getContext('2d', { willReadFrequently: true });
  const photo = images[0];
  photo.style.cursor = 'crosshair';
  photo.tabIndex = 0;

  function pixelAt(img, x, y) {
    ctx.drawImage(img, 0, 0);
    return ctx.getImageData(x, y, 1, 1).data;
  }
  function probe(x, y) {
    if (!images.every(img => img.complete && img.naturalWidth)) return;
    const meas = pixelAt(images[1], x, y);
    const sources = [images[2], images[3], images[4]].map(img => pixelAt(img, x, y)[0]);
    const mains = pixelAt(images[5], x, y)[0];
    const fused = pixelAt(images[0], x, y);
    if (mains === 0) {
      out.textContent = `(${x + data.x}, ${y + data.y}) · 主焦未定：共同有效证据不足，全部通道不可测`;
      return;
    }
    const parts = channelNames.map((name, c) => {
      const ok = meas[c] === 255;
      if (!ok) return `${name}：不可测`;
      return `${name}：码 ${fused[c]}（${layerName(data, sources[c])}）`;
    });
    out.textContent = `(${x + data.x}, ${y + data.y}) · 主焦 ${layerName(data, mains)} · ` + parts.join(' · ');
  }
  photo.addEventListener('click', event => {
    const rect = photo.getBoundingClientRect();
    const x = Math.min(data.width - 1, Math.floor((event.clientX - rect.left) * data.width / rect.width));
    const y = Math.min(data.height - 1, Math.floor((event.clientY - rect.top) * data.height / rect.height));
    probe(x, y);
  });
  return out;
}

function layerReport(data) {
  const rows = data.layers.map(layer => {
    const cells = [
      layer.name,
      `${layer.shift.x}, ${layer.shift.y}`,
      layer.qualified ? '合格' : `不合格：${layer.reason || '证据不足'}`
    ];
    for (let c = 0; c < 3; c += 1) {
      const ch = layer.channels[c];
      if (!ch.gain) {
        cells.push('—');
        continue;
      }
      const err = ch.holdoutError === null || ch.holdoutError === undefined
        ? '—'
        : Math.abs(ch.holdoutError).toFixed(2);
      cells.push(`g=${ch.gain.toFixed(4)} b=${ch.bias.toFixed(2)} 支持${ch.support}阶 中灰误差${err}`);
    }
    return cells;
  });
  return table(
    ['焦平面', '平移', '标定状态', '红通道 r=g·x+b', '绿通道 r=g·x+b', '蓝通道 r=g·x+b'],
    rows
  );
}

async function present(data) {
  const items = [
    { data: data.fused, label: '下载校准合成 PNG', name: 'calibrated.png' },
    { data: data.measurable, label: '下载可测性掩码（白=可测）', name: 'measurable.png' },
    { data: data.sourcesR, label: '下载红通道来源层图', name: 'sources-r.png' },
    { data: data.sourcesG, label: '下载绿通道来源层图', name: 'sources-g.png' },
    { data: data.sourcesB, label: '下载蓝通道来源层图', name: 'sources-b.png' },
    { data: data.mains, label: '下载主焦层图（0=未定）', name: 'mains.png' },
    { data: data.confidence, label: '下载置信度图', name: 'calib-confidence.png' }
  ];
  const grid = gallery(items);
  const images = await Promise.all([...grid.querySelectorAll('img')].map(loadImage));
  const head = element('h2', `共同视野 · ${data.width} × ${data.height} · 主焦未定 ${data.undetermined} 像素`);
  target.replaceChildren(head, grid, probeInspector(data, images), layerReport(data));
}

async function process(input) {
  byId('calib-save').disabled = true;
  message('校准处理中…');
  try {
    const data = await calibrate(input);
    output = data;
    await present(data);
    byId('calib-save').disabled = false;
    message('校准完成');
  } catch (error) {
    message(error.message, true);
  }
}

byId('calib-run').addEventListener('click', () => {
  try {
    process(JSON.parse(textarea.value));
  } catch (error) {
    message(`请求 JSON 无效：${error.message}`, true);
  }
});

byId('calib-demo').addEventListener('click', async () => {
  message('载入校准演示…');
  try {
    const data = await get('/api/calibrate-demo');
    textarea.value = JSON.stringify(data, null, 2);
    await process(data);
  } catch (error) {
    message(error.message, true);
  }
});

byId('calib-save').addEventListener('click', () => {
  download('focus-strata-calibrated.json', JSON.stringify(output, null, 2));
});
