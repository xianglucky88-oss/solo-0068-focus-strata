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
