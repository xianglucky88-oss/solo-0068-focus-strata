import { element } from './dom.js';
import { table } from './table.js';
import { fmt } from './markers.js';

// registration 渲染标记配准报告：配对边的位移与取舍，以及离群标记。
export function registration(data) {
  const rep = data.registration;
  if (!rep) return null;
  const wrap = element('div');
  wrap.append(element('h3', '标记区配准'));

  const edgeRows = (rep.edges ?? []).map(e => [
    e.name,
    `${e.planeA} ↔ ${e.planeB}`,
    `${fmt(e.dx)}, ${fmt(e.dy)}`,
    e.ncc ? fmt(Math.round(e.ncc * 1000) / 1000) : '—',
    e.kept ? '采用' : '离群'
  ]);
  wrap.append(table(['标记', '同名配对', '位移 (x, y)', '相关度', '状态'], edgeRows));

  if (rep.outliers?.length) {
    const note = element('p');
    note.className = 'error';
    note.textContent = `标出 ${rep.outliers.length} 条与一致证据冲突的离群配对，对应层已由其余证据保留。`;
    wrap.append(note);
  }
  return wrap;
}
