export const fields = [{
  key: 'channel',
  label: '输入通道',
  options: [['color', '彩色焦层'], ['gray16', '暗场灰度 · 16 位定量']]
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
