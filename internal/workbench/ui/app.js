import { get, post, run } from './http.js';
import { mount } from './form.js';
import { editor } from './request.js';
import { status } from './status.js';
import { download } from './download.js';
import { present } from './result.js';
import { presentTraining, presentVerify, presentTrainFailure } from './fineline.js';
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
    present(target, data);
    output = data;
    save.disabled = false;
    message('处理完成');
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
async function train(input, onTrained) {
  const id = ++revision;
  save.disabled = true;
  message('细线训练中…');
  try {
    const data = await post('/api/fineline/train', input);
    if (id !== revision) return;
    presentTraining(target, data, onTrained?.(data));
    message('细线训练完成');
  } catch (error) {
    if (id !== revision) return;
    report(error);
    if (error.data?.pairs || error.data?.conflicts) presentTrainFailure(target, error.data);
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
byId('fineline-demo').addEventListener('click', async () => {
  const id = ++revision;
  try {
    message('载入细线演示…');
    const bundle = await get('/api/fineline/demo');
    if (id !== revision) return;
    set(bundle.train);
    await train(bundle.train, data => () => {
      const next = {
        ...bundle.run,
        fineline: {
          ...bundle.run.fineline,
          setting: data.setting
        }
      };
      set(next);
      return process(next);
    });
  } catch (error) {
    reportFor(error, id);
  }
});
byId('fineline-train').addEventListener('click', () => {
  try {
    train(edit.read());
  } catch (error) {
    report(error);
  }
});
byId('fineline-verify').addEventListener('click', async () => {
  const id = ++revision;
  try {
    const data = await post('/api/fineline/verify', edit.read());
    if (id !== revision) return;
    presentVerify(target, data);
    message(data.valid ? '细线设置记录有效' : '细线设置记录已失效', !data.valid);
  } catch (error) {
    reportFor(error, id);
  }
});
save.addEventListener('click', () => download('focus-strata-result.json', JSON.stringify(output, null, 2)));
bindAsset(byId('asset'), edit.read, set, process, report);
reset();
