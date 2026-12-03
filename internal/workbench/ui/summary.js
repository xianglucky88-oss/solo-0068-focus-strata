import { element } from './dom.js';
import { table } from './table.js';
export const planeColors = ['#e96e5e', '#76d182', '#5ca9f6', '#edc95b', '#c581e4', '#4dcfca', '#f69954', '#b6c0cf'];
export function summary(data) {
  const tab = table(['焦平面', '配准平移', '来源覆盖'], data.planes.map(p => [p.name, `${p.shift.x}, ${p.shift.y}`, `${(100 * p.pixels / (data.width * data.height)).toFixed(1)}%`]));
  for (const [index, row] of Array.from(tab.querySelectorAll('tbody tr')).entries()) {
    const color = element('span', ' ● ');
    color.style.color = planeColors[index];
    row.cells[0].prepend(color);
  }
  const wrap = element('div');
  wrap.append(tab);
  if (data.masked) {
    const note = element('p');
    note.className = 'summary-note';
    const missing = data.missing ?? 0;
    note.textContent = `参考层视野共 ${data.width * data.height} 像素；全层缺测 ${missing} 像素（合成图与来源图透明，点取显示缺测，来源计数跳过）。各层覆盖比例按参考层总面积计算，合计可能小于 100%。`;
    wrap.append(note);
  }
  return wrap;
}
