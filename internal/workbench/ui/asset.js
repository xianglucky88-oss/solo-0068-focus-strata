function encode(file) {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve({
      name: file.name,
      png: reader.result.split(',')[1]
    });
    reader.onerror = () => reject(reader.error);
    reader.readAsDataURL(file);
  });
}

const GROUP_PATTERN = /^(.*)[-_](\d+)$/;

// groupFiles 按文件名把复拍原片归入焦层高度：
// `高度名-1.png` / `高度名_2.png` / `高度名-3.png` 归为同一组并按序号排序；
// 不符合“名称-序号”约定的文件各自成为一个只有单张原片的焦层。
// 若所有文件都不带序号，则退回旧的扁平序列流程（每个文件一个焦层）。
function groupFiles(files) {
  const order = [];
  const byName = new Map();
  let matched = 0;
  for (const file of files) {
    const stem = file.name.replace(/\.[^.]+$/, '');
    const match = GROUP_PATTERN.exec(stem);
    if (match && match[1].trim() !== '') {
      const name = match[1].trim();
      if (!byName.has(name)) {
        byName.set(name, []);
        order.push(name);
      }
      byName.get(name).push({ order: Number(match[2]), file });
      matched++;
    } else {
      const name = stem;
      if (!byName.has(name)) {
        byName.set(name, []);
        order.push(name);
      }
      byName.get(name).push({ order: 0, file });
    }
  }
  const groups = order.map(name => {
    const items = byName.get(name).sort((a, b) => a.order - b.order || a.file.name.localeCompare(b.file.name));
    return { name, items };
  });
  return { groups, grouped: matched > 0 };
}

export function bindAsset(target, read, set, process, report) {
  const input = target.querySelector('input');
  input.addEventListener('change', async () => {
    const files = Array.from(input.files).sort((a, b) => a.name.localeCompare(b.name));
    if (!files.length) return;
    try {
      if (files.reduce((size, file) => size + file.size, 0) > 11 * 1024 * 1024) {
        throw new Error('PNG 总大小不超过 11 MiB');
      }
      const scalars = (() => {
        try {
          const current = read();
          return { shift: current.shift, radius: current.radius, mode: current.mode, sharpness: current.sharpness };
        } catch {
          return {};
        }
      })();
      const { groups, grouped } = groupFiles(files);
      let req;
      if (!grouped) {
        if (files.length < 2 || files.length > 8) throw new Error('选择 2–8 张 PNG（单次采集序列）');
        req = { ...scalars, planes: await Promise.all(files.map(encode)) };
      } else {
        if (groups.length < 2 || groups.length > 8) throw new Error('焦层高度数量必须为 2–8 个');
        for (const group of groups) {
          if (group.items.length < 1 || group.items.length > 3) {
            throw new Error(`焦层「${group.name}」有 ${group.items.length} 张复拍，每个高度只能提供 1–3 张`);
          }
        }
        const built = await Promise.all(groups.map(async group => ({
          name: group.name,
          shots: await Promise.all(group.items.map(async item => encode(item.file)))
        })));
        req = { ...scalars, groups: built };
      }
      set(req);
      await process(req);
    } catch (error) {
      report(error);
    } finally {
      input.value = '';
    }
  });
}
