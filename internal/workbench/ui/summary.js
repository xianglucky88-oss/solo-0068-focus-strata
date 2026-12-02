import { element } from './dom.js';
import { table } from './table.js';
export const planeColors = ['#e96e5e', '#76d182', '#5ca9f6', '#edc95b', '#c581e4', '#4dcfca', '#f69954', '#b6c0cf'];

function shotCount(p) {
  return p.shots ?? p.captures ?? p.frames ?? 1;
}

function evidenceValue(p) {
  const value = p.evidence ?? p.repeat_evidence;
  return typeof value === 'number' ? value : 1;
}

// repeatCell 显示该焦层高度的复拍依据：片数与静止证据覆盖；
// 只有一张原片时给出明确的“缺少复拍依据”标记。
function repeatCell(p) {
  const cell = element('span');
  const shots = shotCount(p);
  if (shots >= 2) {
    cell.className = 'repeat-ok';
    cell.textContent = `${shots} 张复拍 · 静止证据 ${(100 * evidenceValue(p)).toFixed(0)}%`;
    if (p.note) cell.title = p.note;
  } else {
    cell.className = 'repeat-missing';
    cell.textContent = '1 张 · 缺少复拍依据';
    cell.title = p.note || '该高度只提供了一张原片，按单次采集流程处理';
  }
  return cell;
}

export function summary(data) {
  const total = data.width * data.height;
  const tab = table(['焦层高度', '复拍依据', '配准平移', '来源覆盖'], data.planes.map(p => [
    p.name,
    repeatCell(p),
    `${p.shift?.x ?? 0}, ${p.shift?.y ?? 0}`,
    `${(100 * p.pixels / total).toFixed(1)}%`
  ]));
  for (const [index, row] of Array.from(tab.querySelectorAll('tbody tr')).entries()) {
    const color = element('span', ' ● ');
    color.style.color = planeColors[index] ?? '#b6c0cf';
    row.cells[0].prepend(color);
  }
  return tab;
}

// repeatNotice 汇总哪些焦层高度缺少复拍依据，供操作者直接核查。
export function repeatNotice(data) {
  const box = element('div');
  box.className = 'repeat-notice';
  const missing = data.planes.filter(p => shotCount(p) < 2);
  const repeated = data.planes.filter(p => shotCount(p) >= 2);
  if (missing.length > 0) {
    const line = element('p');
    const strong = element('strong', '缺少复拍依据的焦层：');
    line.append(strong, document.createTextNode(missing.map(p => p.name).join('、') +
      '（仅 1 张原片，按单次采集流程处理；不影响其余复拍组的微粒剔除）。'));
    box.append(line);
  }
  if (repeated.length > 0) {
    box.append(element('p', `已按 ${repeated.map(p => `${p.name}（${shotCount(p)} 张）`).join('、')} 的采集次序复拍校正，移动微粒的瞬时高焦度已排除。`));
  }
  return box;
}
