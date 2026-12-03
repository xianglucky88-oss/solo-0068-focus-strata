import { element, labeled } from './dom.js';

const palette = ['#e96e5e', '#76d182', '#5ca9f6', '#edc95b', '#c581e4', '#4dcfca', '#f69954', '#b6c0cf'];

const colorFor = name => {
	let h = 0;
	for (const ch of name) h = (h * 31 + ch.codePointAt(0)) >>> 0;
	return palette[h % palette.length];
};

const fmt = v => (Math.round(v * 100) / 100).toString();

// mountMarkerEditor 在 container 内挂载标记框编辑器。
// read() 返回当前请求对象；onMarkers(boxes) 把新框写回请求。
// 返回 sync(input)，在请求整体变化（载入演示/文件/选图）后刷新视图。
export function mountMarkerEditor(container, read, onMarkers, report) {
	const planeSelect = element('select');
	const nameInput = element('input');
	nameInput.type = 'text';
	nameInput.placeholder = '同名标记用同一名称';
	const nameList = element('datalist');
	nameList.id = 'marker-names';
	nameInput.setAttribute('list', 'marker-names');
	const canvas = element('canvas');
	const hint = element('p', '选择原片与标记名称，在图上拖拽框出查找范围；标记可偏离框中心。');
	const list = element('div');
	list.className = 'scroll marker-list';

	let current = 0;
	let images = [];
	let drag = null;

	const boxes = () => read().markers ?? [];
	const planes = () => read().planes ?? [];

	function rebuildSelect() {
		const names = planes().map(p => p.name);
		planeSelect.replaceChildren();
		for (const name of names) {
			planeSelect.append(new Option(name, name));
		}
		if (names.length) planeSelect.value = names[Math.min(current, names.length - 1)];
		current = Math.max(0, names.indexOf(planeSelect.value));
	}

	function rebuildNameList() {
		const names = [...new Set(boxes().map(b => b.name))];
		nameList.replaceChildren(...names.map(n => new Option(n)));
	}

	async function loadImages() {
		images = await Promise.all(planes().map(p => new Promise((resolve, reject) => {
			const img = new Image();
			img.onload = () => resolve(img);
			img.onerror = () => reject(new Error(`无法解码原片 ${p.name}`));
			img.src = `data:image/png;base64,${p.png}`;
		})));
		draw();
	}

	function draw() {
		const img = images[current];
		if (!img) return;
		canvas.width = img.naturalWidth;
		canvas.height = img.naturalHeight;
		const ctx = canvas.getContext('2d');
		ctx.drawImage(img, 0, 0);
		const planeName = planes()[current]?.name;
		ctx.lineWidth = 2;
		ctx.font = '12px system-ui';
		for (const b of boxes()) {
			if (b.plane !== planeName) continue;
			ctx.strokeStyle = colorFor(b.name);
			ctx.strokeRect(b.x + 0.5, b.y + 0.5, b.width - 1, b.height - 1);
			ctx.fillStyle = colorFor(b.name);
			ctx.fillText(b.name, b.x + 2, Math.max(12, b.y - 3));
		}
		if (drag) {
			ctx.strokeStyle = '#ffffff';
			ctx.setLineDash([4, 3]);
			ctx.strokeRect(drag.x + 0.5, drag.y + 0.5, drag.width - 1, drag.height - 1);
			ctx.setLineDash([]);
		}
	}

	function toImagePoint(event) {
		const rect = canvas.getBoundingClientRect();
		const img = images[current];
		const x = (event.clientX - rect.left) * (img.naturalWidth / rect.width);
		const y = (event.clientY - rect.top) * (img.naturalHeight / rect.height);
		return {
			x: Math.max(0, Math.min(img.naturalWidth - 1, Math.round(x))),
			y: Math.max(0, Math.min(img.naturalHeight - 1, Math.round(y)))
		};
	}

	canvas.addEventListener('pointerdown', event => {
		if (!images[current]) return;
		canvas.setPointerCapture(event.pointerId);
		const p = toImagePoint(event);
		drag = { x0: p.x, y0: p.y, x: p.x, y: p.y, width: 0, height: 0 };
	});
	canvas.addEventListener('pointermove', event => {
		if (!drag) return;
		const p = toImagePoint(event);
		drag = {
			...drag,
			x: Math.min(drag.x0, p.x), y: Math.min(drag.y0, p.y),
			width: Math.abs(p.x - drag.x0) + 1, height: Math.abs(p.y - drag.y0) + 1
		};
		draw();
	});
	canvas.addEventListener('pointerup', () => {
		if (!drag) return;
		const rect = drag;
		drag = null;
		const name = nameInput.value.trim();
		if (!name) {
			report('请先填写标记名称');
			draw();
			return;
		}
		if (rect.width < 6 || rect.height < 6) {
			report('标记框至少需要 6 × 6 像素');
			draw();
			return;
		}
		const next = boxes().filter(b => !(b.plane === planes()[current].name && b.name === name));
		next.push({ plane: planes()[current].name, name, x: rect.x, y: rect.y, width: rect.width, height: rect.height });
		onMarkers(next);
	});

	planeSelect.addEventListener('change', () => {
		current = planes().findIndex(p => p.name === planeSelect.value);
		draw();
	});

	function renderList() {
		rebuildNameList();
		list.replaceChildren();
		const rows = boxes();
		if (!rows.length) {
			list.append(element('p', '尚未框选标记；留空则使用无标记整像素平移。'));
			return;
		}
		for (let i = 0; i < rows.length; i++) {
			const b = rows[i];
			const row = element('div');
			row.className = 'marker-row';
			const dot = element('span', ' ● ');
			dot.style.color = colorFor(b.name);
			const text = element('span', `${b.plane} · ${b.name} · (${b.x},${b.y}) ${b.width}×${b.height}`);
			const del = element('button', '删除');
			del.type = 'button';
			del.addEventListener('click', () => {
				const next = boxes().filter((_, j) => j !== i);
				onMarkers(next);
			});
			row.append(dot, text, del);
			list.append(row);
		}
	}

	const controls = element('div');
	controls.className = 'inline';
	controls.append(labeled('原片', planeSelect), labeled('标记名称', nameInput), nameList);
	const clearAll = element('button', '清空全部标记');
	clearAll.type = 'button';
	clearAll.addEventListener('click', () => onMarkers([]));
	controls.append(clearAll);

	container.replaceChildren(
		element('h3', '标记区配准（可选）'),
		hint, controls, canvas, list
	);

	function refresh() {
		renderList();
		draw();
	}

	function sync(input) {
		current = Math.min(current, Math.max(0, (input.planes?.length ?? 1) - 1));
		rebuildSelect();
		renderList();
		loadImages().catch(err => report(err.message));
		draw();
	}

	return { sync, refresh };
}

export { fmt };
