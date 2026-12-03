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

function stem(name) {
  return String(name || '').toLowerCase().replace(/[^a-z0-9]+/g, '');
}

export function bindAsset(target, read, set, process, report) {
  const input = target.querySelector('input');
  input.addEventListener('change', async () => {
    const files = Array.from(input.files).sort((a, b) => a.name.localeCompare(b.name));
    if (!files.length) return;
    try {
      if (files.length < 2 || files.length > 8 || files.reduce((size, file) => size + file.size, 0) > 11 * 1024 * 1024) throw new Error('选择 2–8 张 PNG，总大小不超过 11 MiB');
      const req = {
        ...read(),
        planes: await Promise.all(files.map(encode))
      };
      set(req);
      await process(req);
    } catch (error) {
      report(error);
    } finally {
      input.value = '';
    }
  });
}

// bindMaskAsset 把遮罩 PNG 附加到当前请求的焦层上：
// 数量一致时按文件名排序一一对应；否则尝试按文件名主干匹配。
export function bindMaskAsset(input, read, set, process, report) {
  input.addEventListener('change', async () => {
    const files = Array.from(input.files).sort((a, b) => a.name.localeCompare(b.name));
    if (!files.length) return;
    try {
      if (files.length > 8 || files.reduce((size, file) => size + file.size, 0) > 6 * 1024 * 1024) {
        throw new Error('遮罩选择 1–8 张 PNG，总大小不超过 6 MiB');
      }
      const req = read();
      const planes = Array.isArray(req.planes) ? req.planes : [];
      if (!planes.length) throw new Error('请先载入焦层 PNG（或在高级 JSON 中提供 planes），再载入遮罩');
      const masks = await Promise.all(files.map(encode));
      const used = new Set();
      const attached = planes.map((plane, index) => {
        let mask = null;
        if (masks.length === planes.length) {
          mask = masks[index].png;
          used.add(index);
        } else {
          const planeStem = stem(plane.name).replace(/^(png|image)/, '');
          const hitIndex = masks.findIndex((item, i) => {
            if (used.has(i)) return false;
            const maskStem = stem(item.name).replace(/(mask|valid|invalid|alpha|png)+$/g, '');
            return planeStem.length >= 3 && maskStem.length >= 2 &&
              (maskStem.includes(planeStem) || planeStem.includes(maskStem));
          });
          if (hitIndex >= 0) {
            used.add(hitIndex);
            mask = masks[hitIndex].png;
          }
        }
        if (!mask) {
          throw new Error(`遮罩数量（${masks.length}）与焦层数量（${planes.length}）不一致，且无法按文件名匹配第 ${index + 1} 张：${plane.name || ''}`);
        }
        return { ...plane, mask };
      });
      if (used.size < masks.length) {
        throw new Error('部分遮罩文件未能对应到焦层，请让遮罩与焦层数量一致或使用可匹配的文件名');
      }
      req.planes = attached;
      req.masked = true;
      set(req);
      await process(req);
    } catch (error) {
      report(error);
    } finally {
      input.value = '';
    }
  });
}
