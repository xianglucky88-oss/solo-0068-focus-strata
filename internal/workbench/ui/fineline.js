import { element } from './dom.js';
import { table } from './table.js';
import { fileLink } from './download.js';
const pct = value => `${(100 * value).toFixed(1)}%`;
const sources = weights => (weights ?? []).map(w => `${w.plane} ${pct(w.weight)}`).join('，') || '—';
const rect = r => `(${r.x}, ${r.y}) · ${r.width} × ${r.height}`;
function regionTable(regions) {
  return table(['区', '状态', '主层', '主层占比', '参与来源', '串纹实测（上限）', '参考坐标'], regions.map(r => [r.index + 1, r.pass ? '通过' : `未通过：${r.reason ?? ''}`, r.main ?? '—', r.mainWeight != null ? pct(r.mainWeight) : '—', sources(r.weights), r.probe ? `亮纹 ${r.probe.line.diff} · 背景 ${r.probe.background.diff}（${r.probe.crosstalk}）` : '—', rect(r)]));
}
function witnessTable(witnesses) {
  return table(['同名点（参考坐标）', '期望读数', '实测读数', '实际点差', '容差', '状态'], witnesses.map(w => [`(${w.x}, ${w.y})`, w.expect, w.actual < 0 ? '—' : w.actual, w.diff < 0 ? '—' : w.diff, w.tolerance, w.pass ? '通过' : `未通过${w.reason ? '：' + w.reason : ''}`]));
}
function setSections(title, sets) {
  const parts = [element('h3', title)];
  for (const set of sets ?? []) {
    parts.push(element('h3', `${set.name || '未命名组'} · ${set.pass ? '通过' : '未通过'}`), regionTable(set.regions), element('h3', '同名点'), witnessTable(set.witnesses));
  }
  return parts;
}
function settingLine(setting) {
  return element('p', `焦度半径 ${setting.radius} · 加权强度 ${setting.strength}${setting.fingerprint ? ` · 数据指纹 ${setting.fingerprint}` : ''}`);
}
export function presentTraining(target, data, onApply) {
  const parts = [element('h2', '细线设置训练完成'), settingLine(data.setting), ...setSections('训练组', data.train), ...setSections('留出组', data.holdout)];
  const bar = element('p');
  bar.append(fileLink('fineline-setting.json', btoa(JSON.stringify(data.setting, null, 2)), 'application/json', '下载设置 JSON'));
  if (onApply) {
    const apply = element('button', '用该设置合成演示新试片');
    apply.type = 'button';
    apply.addEventListener('click', onApply);
    bar.append(' ', apply);
  }
  parts.push(bar);
  target.replaceChildren(...parts);
}
export function presentVerify(target, data) {
  const parts = [element('h2', data.valid ? '细线设置记录有效' : '细线设置记录已失效'), settingLine(data.setting), element('p', `数据指纹${data.fingerprintMatch ? '一致' : '不一致'}：${data.fingerprint}`), ...setSections('训练组', data.train), ...setSections('留出组', data.holdout)];
  target.replaceChildren(...parts);
}
export function presentTrainFailure(target, data) {
  const parts = [element('h2', '细线设置训练未通过'), element('p', data.error)];
  if (data.setting) parts.push(settingLine(data.setting));
  for (const pair of data.pairs ?? []) {
    parts.push(element('h3', `候选：焦度半径 ${pair.radius} · 加权强度 ${pair.strength}`), ...setSections('训练组', pair.sets));
  }
  if (data.conflicts) parts.push(element('h3', '发生冲突的实际点差'), ...setSections('留出组', data.conflicts));
  target.replaceChildren(...parts);
}
export function finelineTable(report) {
  const wrap = element('div');
  wrap.append(element('h3', `细线区 · 焦度半径 ${report.setting.radius} · 加权强度 ${report.setting.strength}`), table(['区', '状态', '主层', '主层占比', '参与来源', '参考坐标'], report.regions.map(r => [r.index + 1, r.status === 'verified' ? '已核验' : `未核验：${r.reason ?? ''}`, r.main ?? '—', r.mainWeight != null ? pct(r.mainWeight) : '—', sources(r.weights), rect(r)])));
  return wrap;
}
