export const fields = [{
  key: 'masked',
  label: '像素有效区域标注（每张 PNG 配遮罩，按参考层尺寸合成）',
  type: 'checkbox'
}, {
  key: 'shift',
  label: '允许的最大平移 (px)',
  min: 0,
  max: 10
}, {
  key: 'radius',
  label: '局部清晰度半径',
  min: 1,
  max: 8
}, {
  key: 'mode',
  label: '融合方式',
  options: [['hard', '择优'], ['soft', '按清晰度加权']]
}, {
  key: 'sharpness',
  label: '加权聚焦强度',
  min: 1,
  max: 8,
  step: 0.1
}];
