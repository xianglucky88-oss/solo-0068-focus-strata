import { setStatus } from './gap-dom.js';
import { present } from './gap-result.js';

const byId = id => document.getElementById(id);
const requestBox = byId('request');
const save = byId('save');
const target = byId('result');
let output = null;

async function call(path, options) {
  const response = await fetch(path, options);
  const data = await response.json();
  if (!response.ok) throw new Error(data.error || `HTTP ${response.status}`);
  return data;
}

function readRequest() {
  const text = requestBox.value.trim();
  if (!text) throw new Error('请先载入演示或粘贴请求 JSON');
  return JSON.parse(text);
}

async function run() {
  save.disabled = true;
  setStatus('比对中…');
  try {
    const request = readRequest();
    const report = await call('/api/inspect', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(request),
    });
    present(target, request, report);
    output = report;
    save.disabled = false;
    setStatus('比对完成');
  } catch (error) {
    setStatus(error.message, true);
  }
}

byId('run').addEventListener('click', run);
byId('demo').addEventListener('click', async () => {
  setStatus('载入演示…');
  try {
    const demo = await call('/api/inspect-demo');
    requestBox.value = JSON.stringify(demo, null, 2);
    await run();
  } catch (error) {
    setStatus(error.message, true);
  }
});
save.addEventListener('click', () => {
  const href = URL.createObjectURL(new Blob([JSON.stringify(output, null, 2)], { type: 'application/json' }));
  const link = document.createElement('a');
  link.href = href;
  link.download = 'gap-inspection-result.json';
  link.click();
  setTimeout(() => URL.revokeObjectURL(href), 1000);
});
byId('json-file').addEventListener('change', event => {
  const file = event.target.files[0];
  if (!file) return;
  const reader = new FileReader();
  reader.onload = () => {
    requestBox.value = reader.result;
    setStatus('已载入请求文件');
  };
  reader.readAsText(file);
});
