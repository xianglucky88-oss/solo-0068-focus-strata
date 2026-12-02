import { el, badge } from './gap-dom.js';
import { inspector } from './gap-inspector.js';

const REGION_KINDS = [
  ['new_gaps', '新增缺口', 'region-new'],
  ['recovered_gaps', '恢复区域', 'region-recovered'],
  ['persistent_gaps', '持续缺口', 'region-persistent'],
  ['incomparable_ranges', '不可比较范围', 'region-uncompared'],
];

export function present(target, request, report) {
  const view = inspector(request, report);
  const root = el('div');
  const status = el('h2', `刻线 ${report.line_id} · `);
  const statusBadge = badge(report.status);
  status.append(statusBadge);
  root.append(status);
  if (report.reason) {
    root.append(el('p', report.reason));
  }
  root.append(el('p',
    `最短可报告缺口 ${report.min_gap}；可比较实体范围 ${fmt(report.comparable_from)} – ${fmt(report.comparable_to)}`));

  for (const [key, title, cls] of REGION_KINDS) {
    root.append(regionBlock(title, cls, report[key] || []));
  }

  for (const key of ['baseline', 'rescan']) {
    root.append(sessionBlock(report[key], key, view));
  }
  root.append(view.box);
  target.replaceChildren(root);
}

function regionBlock(title, cls, regions) {
  const block = el('div');
  block.append(el('h3', title));
  if (regions.length === 0) {
    block.append(el('p', '无'));
    return block;
  }
  const list = el('ul');
  for (const r of regions) {
    const item = el('li',
      `${fmt(r.from)} – ${fmt(r.to)}（第 ${r.from_cell} – ${r.to_cell} 格）`);
    item.className = cls;
    const frames = [];
    if (r.baseline_frames?.length) frames.push(`原扫：${r.baseline_frames.join('、')}`);
    if (r.rescan_frames?.length) frames.push(`复扫：${r.rescan_frames.join('、')}`);
    if (frames.length) item.append(document.createTextNode(` · ${frames.join('；')}`));
    list.append(item);
  }
  block.append(list);
  return block;
}

function sessionBlock(session, key, view) {
  const block = el('div');
  const title = el('h3', `${session.name}（${key === 'baseline' ? '原扫' : '复扫'}）`);
  block.append(title, badge(session.line_confirmed ? 'comparable' : 'incomparable'));
  block.append(el('p',
    `实测间距 ${fmt(session.spacing)}；格范围 ${fmt(session.comparable_from)} – ${fmt(session.comparable_to)}`));
  for (const note of session.notes || []) {
    block.append(el('p', note));
  }
  for (const marker of session.markers) {
    const line = marker.matched
      ? `标记 ${marker.identity}：匹配 ${marker.frame}，相关分 ${fmt(marker.score)}，中心 (${fmt(marker.x)}, ${fmt(marker.y)})`
      : `标记 ${marker.identity}：无法确认（${marker.reason || '证据不足'}）`;
    block.append(el('p', line));
  }
  block.append(cellStrip(session, key, view));
  block.append(cellTable(session, key, view));
  return block;
}

function cellStrip(session, sessionKey, view) {
  const strip = el('div');
  strip.className = 'cells';
  for (const cell of session.cells) {
    const chip = el('div');
    chip.className = `cell-chip ${cell.state}`;
    const button = el('button', String(cell.index));
    button.title = cellTitle(cell);
    if (cell.evidence) {
      button.addEventListener('click', () => view.show(session.name, cell));
    } else {
      button.disabled = true;
    }
    chip.append(button);
    strip.append(chip);
  }
  return strip;
}

function cellTable(session, sessionKey, view) {
  const wrap = el('div');
  wrap.className = 'scroll';
  const table = el('table');
  table.append(el('thead', el('tr',
    el('th', '格号'), el('th', '实体范围'), el('th', '状态'), el('th', '判定依据'), el('th', '证据'))));
  const body = el('tbody');
  for (const cell of session.cells) {
    const evidence = cell.evidence
      ? el('button', `${cell.evidence.frame}`)
      : el('span', '—');
    evidence.className = 'evidence-link';
    if (cell.evidence) {
      evidence.addEventListener('click', () => view.show(session.name, cell));
    }
    body.append(el('tr',
      el('td', String(cell.index)),
      el('td', `${fmt(cell.from)} – ${fmt(cell.to)}`),
      el('td', badge(cell.state)),
      el('td', cell.reason || (cell.evidence
        ? `相对对比度 ${fmt(cell.evidence.relative_contrast)}`
        : '证据不足')),
      el('td', evidence),
    ));
  }
  table.append(body);
  wrap.append(table);
  return wrap;
}

function cellTitle(cell) {
  return `第 ${cell.index} 格：${cell.state}${cell.evidence ? `（${cell.evidence.frame}）` : ''}`;
}

function fmt(v) {
  if (v === undefined || v === null) return '—';
  return Number(v).toFixed(2).replace(/\.?0+$/, '');
}
