import { element, labeled } from './dom.js';
import { fields } from './fields.js';
export function mount(form, update) {
  const controls = fields.map(({
    key,
    label,
    options,
    min,
    max,
    step,
    type
  }) => {
    const control = element(options ? 'select' : 'input');
    if (options) {
      for (const [value, name] of options) {
        const option = element('option', name);
        option.value = value;
        control.append(option);
      }
    } else if (type === 'checkbox') {
      control.type = 'checkbox';
    } else {
      Object.assign(control, {
        type: 'number',
        min,
        max,
        step: step ?? 1,
        required: true
      });
    }
    control.addEventListener('change', () => {
      if (control.type === 'checkbox') {
        update(key, control.checked);
      } else if (control.checkValidity()) {
        update(key, options ? control.value : control.valueAsNumber);
      }
    });
    form.append(labeled(label, control));
    return [key, control];
  });
  return input => {
    for (const [key, control] of controls) {
      if (control.type === 'checkbox') {
        control.checked = Boolean(input[key]);
      } else {
        control.value = input[key] ?? '';
      }
    }
  };
}
