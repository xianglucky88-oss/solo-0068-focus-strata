import { element } from './dom.js';
import { table } from './table.js';
import { fmt } from './markers.js';
export const planeColors = ['#e96e5e', '#76d182', '#5ca9f6', '#edc95b', '#c581e4', '#4dcfca', '#f69954', '#b6c0cf'];
export function summary(data) {
  const tab = table(['焦平面', '配准平移 (x, y)', '来源覆盖'], data.planes.map(p => [p.name, `${fmt(p.shift.x)}, ${fmt(p.shift.y)}`, `${(100 * p.pixels / (data.width * data.height)).toFixed(1)}%`]));
  for (const [index, row] of Array.from(tab.querySelectorAll('tbody tr')).entries()) {
    const color = element('span', ' ● ');
    color.style.color = planeColors[index];
    row.cells[0].prepend(color);
  }
  return tab;
}
