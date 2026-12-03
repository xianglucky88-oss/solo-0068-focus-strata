import { element } from './dom.js';
import { table } from './table.js';
import { fileLink } from './download.js';

const STATUS_NAME = {
  known: '已知',
  multipeak: '多峰',
  lack: '缺证',
  unknown: '未知'
};
const STATUS_COLOR = {
  known: '#76d182',
  multipeak: '#c581e4',
  lack: '#f69954',
  unknown: '#b6c0cf'
};

function badge(status) {
  const span = element('span', STATUS_NAME[status] ?? status);
  span.style.color = STATUS_COLOR[status] ?? '#b6c0cf';
  span.style.fontWeight = '700';
  return span;
}

function fmt(v, digits = 3) {
  return v == null ? '—' : Number(v).toFixed(digits);
}

export function measurementPanel(data) {
  const m = data.measurement;
  const wrap = element('section');
  wrap.setAttribute('aria-label', '斜测线测量结果');
  wrap.append(element('h2', `斜测线超阈测量 · 阈值 Z = ${fmt(m.thresholdZ, 2)} ${m.unit}`));

  // 高度图（含测线与超阈区间标注）。
  const mapFigure = element('figure');
  const mapImg = element('img');
  mapImg.src = `data:image/png;base64,${m.heightMap}`;
  mapImg.alt = '高度图';
  const cap = element('figcaption');
  cap.append(fileLink('height-map.png', m.heightMap, 'image/png', '下载高度图（含测线、超阈区间、未知段）'));
  mapFigure.append(mapImg, cap);
  wrap.append(mapFigure);

  // 长度汇总。
  const summary = element('div');
  summary.className = 'length-summary';
  summary.append(
    stat('已知超阈实物总长度', `${fmt(m.knownLength)} ${m.unit}`, '#76d182'),
    stat('未知段长度', `${fmt(m.unknownLength)} ${m.unit}`, '#edc95b'),
    stat('测线实物总长', `${fmt(m.totalLength)} ${m.unit}`, '#f0f3ed')
  );
  wrap.append(summary);

  // 超阈区间表。
  wrap.append(element('h3', '测线上已知超阈区间'));
  if (!m.overIntervals.length) {
    wrap.append(element('p', '没有边界校验通过的已知超阈区间。'));
  } else {
    const rows = m.overIntervals.map(iv => [
      iv.windowId,
      `(${fmt(iv.from.x, 1)}, ${fmt(iv.from.y, 1)})`,
      `(${fmt(iv.to.x, 1)}, ${fmt(iv.to.y, 1)})`,
      `${fmt(iv.length)} ${m.unit}`,
      iv.boundaryOK ? '通过' : '超差'
    ]);
    wrap.append(table(['条纹窗', '起点', '终点', '实物长度', '边界校验'], rows));
  }

  // 各条纹窗判定。
  wrap.append(element('h3', '条纹窗焦高判定'));
  const winRows = m.windows.map(w => [
    w.id,
    badge(w.status),
    fmt(w.peakZ, 2),
    w.focusZ == null ? '—' : fmt(w.focusZ, 2),
    fmt(w.peakError, 3)
  ]);
  wrap.append(table(['条纹窗', '状态', '独立峰位 Z', '实测焦高 Z', '峰位误差'], winRows));

  // 变换与采样回查（可折叠）。
  const details = element('details');
  details.append(element('summary', '原片变换、明暗取样位置与读数回查'));
  const trRows = m.transforms.map(t => [
    t.planeId,
    t.flipped ? '横向反转' : '正常',
    `(${t.cropX}, ${t.cropY})`,
    `(${t.shiftX}, ${t.shiftY})`,
    `${t.width} × ${t.height}`
  ]);
  details.append(table(['原片身份', '方向', '裁切原点', '整数平移', '片内尺寸'], trRows));
  for (const w of m.windows) {
    details.append(element('h3', `${w.id} · 各片读数`));
    const obsRows = w.observations.map(o => [
      o.planeId,
      fmt(o.z, 2),
      o.side === 'near' ? '峰前' : o.side === 'far' ? '峰后' : '峰位',
      fmt(o.contrast, 1),
      fmt(o.offset, 3),
      o.valid ? '有效' : `无效（${o.reason ?? '—'}）`
    ]);
    details.append(table(['原片', 'Z', '峰侧', '对比(码)', '离峰偏移', '有效性'], obsRows));
  }
  wrap.append(details);
  return wrap;
}

function stat(label, value, color) {
  const box = element('div');
  box.className = 'stat-box';
  const v = element('strong', value);
  v.style.color = color;
  box.append(v, element('span', label));
  return box;
}
