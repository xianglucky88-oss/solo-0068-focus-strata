import { element } from './dom.js';
import { planeColors } from './summary.js';
import { fmt } from './markers.js';

export function inspect(gallery, data) {
	const out = element('p', '点击合成图查看参考帧坐标、采用焦层、该层对应位置与置信度');
	const [photo, source, confidence] = gallery.querySelectorAll('img');
	const canvas = element('canvas');
	canvas.width = data.width;
	canvas.height = data.height;
	const ctx = canvas.getContext('2d', {
		willReadFrequently: true
	});
	photo.style.cursor = 'crosshair';
	photo.tabIndex = 0;
	function pixel(img, x, y) {
		ctx.drawImage(img, 0, 0);
		return ctx.getImageData(x, y, 1, 1).data;
	}
	function probe(x, y) {
		if (!source.complete || !confidence.complete || !source.naturalWidth || !confidence.naturalWidth) return;
		const color = '#' + Array.from(pixel(source, x, y).slice(0, 3), value => value.toString(16).padStart(2, '0')).join('');
		const index = planeColors.indexOf(color);
		const certainty = pixel(confidence, x, y)[0];
		const plane = data.planes[index];
		// 全局参考帧坐标（共同视野偏移 + 局部坐标）。
		const gx = x + data.x;
		const gy = y + data.y;
		let where = '未知平面';
		if (plane) {
			// 回查采用焦层：在该层原片上的对应浮点采样位置。
			const px = gx + plane.shift.x;
			const py = gy + plane.shift.y;
			where = `${plane.name}，该层位置 (${fmt(px)}, ${fmt(py)})`;
		}
		out.textContent = `参考帧 (${gx}, ${gy}) · 采用 ${where} · 置信度 ${(100 * certainty / 255).toFixed(1)}%`;
	}
	photo.addEventListener('click', event => {
		const rect = photo.getBoundingClientRect();
		probe(Math.min(data.width - 1, Math.floor((event.clientX - rect.left) * data.width / rect.width)), Math.min(data.height - 1, Math.floor((event.clientY - rect.top) * data.height / rect.height)));
	});
	photo.addEventListener('keydown', event => {
		if (event.key === 'Enter') probe(Math.floor(data.width / 2), Math.floor(data.height / 2));
	});
	return out;
}
