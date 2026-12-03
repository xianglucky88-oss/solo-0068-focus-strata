import { get, run } from './http.js';
import { mount } from './form.js';
import { editor } from './request.js';
import { status } from './status.js';
import { download } from './download.js';
import { present } from './result.js';
import { presentDual } from './dual-result.js';
import { bindAsset } from './asset.js';
const byId = id => document.getElementById(id);
const form = byId('controls');
const save = byId('save');
const target = byId('result');
const message = status(byId('status'));
const report = error => message(error.message, true);
const setFields = mount(form, (key, value) => {
  try {
    edit.write({
      ...edit.read(),
      [key]: value
    });
  } catch (error) {
    report(error);
  }
});
const edit = editor(byId('request'), byId('json-file'), setFields, report);
const set = value => {
  edit.write(value);
  setFields(value);
};
let output,
  revision = 0;
const reportFor = (error, id) => {
  if (id === revision) report(error);
};
async function process(input) {
  const id = ++revision;
  save.disabled = true;
  message('处理中…');
  try {
    const data = await run(input);
    if (id !== revision) return;
    if (data.composite && data.red && data.green) {
      presentDual(target, data);
    } else {
      present(target, data, input, replacement => {
        set(replacement);
        return process(replacement);
      });
    }
    output = data;
    save.disabled = false;
    message(input.calibration ? '双通道定量合成完成' : '处理完成');
  } catch (error) {
    reportFor(error, id);
  }
}
async function reset() {
  const id = ++revision;
  try {
    const input = await get('/api/demo');
    if (id === revision) {
      set(input);
      await process(input);
    }
  } catch (error) {
    reportFor(error, id);
  }
}
form.addEventListener('submit', event => {
  event.preventDefault();
  try {
    process(edit.read());
  } catch (error) {
    report(error);
  }
});
byId('demo').addEventListener('click', reset);
byId('dual-demo').addEventListener('click', async () => {
  const id = ++revision;
  try {
    const input = await get('/api/dual-demo');
    if (id === revision) {
      set(input);
      await process(input);
    }
  } catch (error) {
    reportFor(error, id);
  }
});
save.addEventListener('click', () => download('focus-strata-result.json', JSON.stringify(output, null, 2)));
bindAsset(byId('asset'), edit.read, set, process, report);
reset();
