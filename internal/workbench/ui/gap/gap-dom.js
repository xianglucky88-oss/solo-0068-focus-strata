const byId = id => document.getElementById(id);
const statusBox = byId('status');

export function setStatus(text, isError = false) {
  statusBox.textContent = text;
  statusBox.className = isError ? 'error' : '';
}

export function el(tag, ...children) {
  const node = document.createElement(tag);
  for (const child of children) {
    if (child === null || child === undefined) continue;
    node.append(child.nodeType ? child : document.createTextNode(String(child)));
  }
  return node;
}

const BADGE_TEXT = {
  line: '刻线',
  gap: '缺口',
  incomparable: '不可比',
  comparable: '可比较',
};

export function badge(state) {
  const span = el('span', BADGE_TEXT[state] || state);
  span.className = `badge badge-${state}`;
  return span;
}
