import { element } from './dom.js';
import { gallery } from './images.js';
import { table } from './table.js';
import { planeColors } from './summary.js';

// 双通道定量合成的结果展示：每个颜色分量的强度、来源平面、置信度分别成组，
// 保证清晰度、取色与来源可以分别核对。
export function presentDual(target, data) {
  const images = gallery([{
    data: data.composite,
    label: '下载双通道合成 PNG',
    name: 'dual-composite.png'
  }, {
    data: data.red,
    label: '下载红通道定量强度',
    name: 'red-channel.png'
  }, {
    data: data.green,
    label: '下载绿通道定量强度',
    name: 'green-channel.png'
  }, {
    data: data.redSources,
    label: '下载红通道来源平面图',
    name: 'red-sources.png'
  }, {
    data: data.greenSources,
    label: '下载绿通道来源平面图',
    name: 'green-sources.png'
  }, {
    data: data.redConfidence,
    label: '下载红通道置信度图',
    name: 'red-confidence.png'
  }, {
    data: data.greenConfidence,
    label: '下载绿通道置信度图',
    name: 'green-confidence.png'
  }]);
  target.replaceChildren(
    element('h2', `双通道定量合成 · 共同视野 ${data.width} × ${data.height}`),
    calibrationPanel(data.calibration),
    images,
    inspectDual(images, data),
    coverageTables(data)
  );
}

function calibrationPanel(calib) {
  const panel = element('section');
  panel.setAttribute('aria-label', '校准响应');
  const fmt = v => Number(v).toFixed(4);
  const rows = [
    ['暗场码值 (R, G)', `${fmt(calib.dark[0])}, ${fmt(calib.dark[1])}`],
    ['纯红响应 (R, G)', `${fmt(calib.redResponse[0])}, ${fmt(calib.redResponse[1])}`],
    ['纯绿响应 (R, G)', `${fmt(calib.greenResponse[0])}, ${fmt(calib.greenResponse[1])}`],
    ['响应矩阵行列式', fmt(calib.determinant)],
    ['校准往返最大残差（码值）', fmt(calib.residual)],
    ['校准样点数', String(calib.samples)]
  ];
  panel.replaceChildren(element('h3', '校准响应（取色可核对）'), table(['项目', '值'], rows));
  return panel;
}

// 点取合成图像素时，分别报告红、绿分量的强度、来源原片与置信度，
// 并指出提供各自清晰细节的原片可能不同。
function inspectDual(gallery, data) {
  const out = element('p', '点击双通道合成图查看红、绿分量各自的强度、来源原片与置信度');
  const imgs = gallery.querySelectorAll('img');
  const [composite, redImg, greenImg, redSrc, greenSrc, redConf, greenConf] = imgs;
  const canvas = element('canvas');
  canvas.width = data.width;
  canvas.height = data.height;
  const ctx = canvas.getContext('2d', { willReadFrequently: true });
  function pixel(img, x, y) {
    ctx.drawImage(img, 0, 0);
    return ctx.getImageData(x, y, 1, 1).data;
  }
  function sourceIndex(img, x, y) {
    const c = pixel(img, x, y).slice(0, 3);
    const hex = '#' + Array.from(c, v => v.toString(16).padStart(2, '0')).join('');
    return planeColors.indexOf(hex);
  }
  function probe(x, y) {
    for (const img of imgs) {
      if (!img.complete || !img.naturalWidth) return;
    }
    const r = pixel(redImg, x, y)[0];
    const g = pixel(greenImg, x, y)[0];
    const rIdx = sourceIndex(redSrc, x, y);
    const gIdx = sourceIndex(greenSrc, x, y);
    const rConf = (100 * pixel(redConf, x, y)[0] / 255).toFixed(1);
    const gConf = (100 * pixel(greenConf, x, y)[0] / 255).toFixed(1);
    const rName = data.redPlanes[rIdx]?.name ?? '未知平面';
    const gName = data.greenPlanes[gIdx]?.name ?? '未知平面';
    out.textContent =
      `(${x + data.x}, ${y + data.y}) · 红 ${r}｜来源 ${rName}｜置信度 ${rConf}%　` +
      `绿 ${g}｜来源 ${gName}｜置信度 ${gConf}%` +
      (rIdx !== gIdx ? '（红绿清晰细节来自不同原片）' : '');
  }
  composite.style.cursor = 'crosshair';
  composite.tabIndex = 0;
  composite.addEventListener('click', event => {
    const rect = composite.getBoundingClientRect();
    const x = Math.min(data.width - 1, Math.floor((event.clientX - rect.left) * data.width / rect.width));
    const y = Math.min(data.height - 1, Math.floor((event.clientY - rect.top) * data.height / rect.height));
    probe(x, y);
  });
  composite.addEventListener('keydown', event => {
    if (event.key === 'Enter') probe(Math.floor(data.width / 2), Math.floor(data.height / 2));
  });
  return out;
}

function coverageTables(data) {
  const wrap = element('div');
  const make = (title, planes) => {
    const tab = table(['焦平面', '配准平移', '来源覆盖'],
      planes.map(p => [p.name, `${p.shift.x}, ${p.shift.y}`, `${(100 * p.pixels / (data.width * data.height)).toFixed(1)}%`]));
    for (const [index, row] of Array.from(tab.querySelectorAll('tbody tr')).entries()) {
      const dot = element('span', ' ● ');
      dot.style.color = planeColors[index];
      row.cells[0].prepend(dot);
    }
    const section = element('section');
    section.replaceChildren(element('h3', title), tab);
    return section;
  };
  wrap.append(make('红通道来源覆盖', data.redPlanes), make('绿通道来源覆盖', data.greenPlanes));
  return wrap;
}
