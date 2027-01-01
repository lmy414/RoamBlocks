export type Side = 'left' | 'right'
export type Widths = Partial<Record<Side, number>>

export function clamp(value: number, min: number, max: number) {
  return Math.min(max, Math.max(min, value))
}

// Reserve space for the center even with both sides at their widest. A narrow
// preview may temporarily shrink a side without overwriting the user's choice.
export function layout(viewport: number, preferred: Widths) {
  const gap = clamp(Math.round(viewport / 90), 8, 14)
  const usable = Math.max(0, viewport - 4 * gap)
  const max = Math.min(340, Math.floor(usable * 0.32))
  const min = Math.min(150, Math.round(usable * 0.13))
  const width = (side: Side, fraction: number) =>
    clamp(preferred[side] ?? Math.round(usable * fraction), min, max)
  return { gap, min, max, left: width('left', 0.2), right: width('right', 0.22) }
}
