export type Side = 'left' | 'right'
export type LeftMode = 'expanded' | 'rail' | 'hidden'
export type Widths = Partial<Record<Side, number>>

export const MIN_CENTER = 320
export const LEFT_DEFAULT = 224
export const LEFT_MIN = 188
export const LEFT_MAX = 256
export const LEFT_RAIL = 60
export const LEFT_SNAP_IN = 128
export const LEFT_SNAP_OUT = 150
export const RIGHT_DEFAULT = 520
export const RIGHT_MIN = 320

export function clamp(value: number, min: number, max: number) {
  return Math.min(max, Math.max(min, value))
}

export function layout(viewport: number, preferred: Widths) {
  const gap = viewport < 590 ? 4 : 8
  const left = clamp(preferred.left ?? LEFT_DEFAULT, LEFT_MIN, LEFT_MAX)
  const defaultRight = clamp(Math.round(viewport * 0.38), 420, 620)
  const maxRight = Math.max(RIGHT_MIN, viewport - gap * 3 - MIN_CENTER)
  const right = clamp(preferred.right ?? defaultRight, RIGHT_MIN, maxRight)
  return {
    gap,
    left,
    right,
    defaultRight,
    minLeft: LEFT_MIN,
    maxLeft: LEFT_MAX,
    minRight: RIGHT_MIN,
    maxRight,
    minCenter: MIN_CENTER,
  }
}

/**
 * Check if opening both side columns leaves enough room for the main chat card.
 * Matches Linear's rule: never squeeze the primary content below MIN_CENTER.
 */
export function wouldSqueezeCenter(viewport: number, leftWidth: number, rightWidth: number, gap: number) {
  const outer = gap * 2
  const gutters = gap * 2
  return viewport - outer - gutters - leftWidth - rightWidth < MIN_CENTER
}
