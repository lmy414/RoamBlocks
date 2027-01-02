import { useCallback, useEffect, useRef, useState, useSyncExternalStore, type CSSProperties, type ReactNode } from 'react'
import paths from '../../../apps/desktop/assets/kubai-line-icons.json'
import {
  clamp,
  layout,
  LEFT_DEFAULT,
  LEFT_RAIL,
  LEFT_SNAP_IN,
  LEFT_SNAP_OUT,
  wouldSqueezeCenter,
  type LeftMode,
  type Side,
  type Widths,
} from './layout'
import s from './Workspace.module.css'

function subscribe(notify: () => void) {
  window.addEventListener('resize', notify)
  return () => window.removeEventListener('resize', notify)
}

type Props = {
  leftMode: LeftMode
  onLeftModeChange: (mode: LeftMode) => void
  rightOpen: boolean
  onToggleRight: () => void
  onRightWidthChange?: (width: number) => void
  left: ReactNode
  right: ReactNode
  children: ReactNode
}

function prefersReducedMotion() {
  return (
    document.documentElement.dataset.toneMotion === 'instant' ||
    matchMedia('(prefers-reduced-motion: reduce)').matches
  )
}

export function Workspace({
  leftMode,
  onLeftModeChange,
  rightOpen,
  onToggleRight,
  onRightWidthChange,
  left,
  right,
  children,
}: Props) {
  const viewport = useSyncExternalStore(subscribe, () => window.innerWidth)
  const [preferred, setPreferred] = useState<Widths>({})
  const [dragging, setDragging] = useState(false)
  const [tugging, setTugging] = useState(false)
  const [ready, setReady] = useState(false)

  const panesRef = useRef<HTMLDivElement>(null)
  const sizes = layout(viewport, preferred)
  const { gap, minLeft, maxLeft, minRight, maxRight } = sizes

  const activeLeftWidth = leftMode === 'rail' ? LEFT_RAIL : sizes.left
  const squeeze = rightOpen && leftMode !== 'hidden' && wouldSqueezeCenter(viewport, activeLeftWidth, sizes.right, gap)
  const effectiveLeftMode: LeftMode = squeeze ? 'hidden' : leftMode
  const effectiveLeftOpen = effectiveLeftMode !== 'hidden'
  const effectiveLeftWidth = effectiveLeftMode === 'rail' ? LEFT_RAIL : sizes.left
  const autoFolded = leftMode !== 'hidden' && squeeze

  const targetLeftWidth = effectiveLeftOpen ? effectiveLeftWidth : 0
  const targetLeftGap = effectiveLeftOpen ? gap : 0
  const targetRightWidth = rightOpen ? sizes.right : 0
  const targetRightGap = rightOpen ? gap : 0

  // Single dual-column damped spring loop lives outside React so motion stays 60/120fps with zero idle CPU.
  const springRef = useRef({
    width: targetLeftWidth,
    velocity: 0,
    target: targetLeftWidth,
    gap: targetLeftGap,
    targetGap: targetLeftGap,
    stiffness: 320,
    damping: 24,
    rWidth: targetRightWidth,
    rVelocity: 0,
    rTarget: targetRightWidth,
    rGap: targetRightGap,
    rTargetGap: targetRightGap,
    rStiffness: 320,
    rDamping: 27,
    raf: 0,
    lastTime: 0,
  })
  const dragModeRef = useRef<LeftMode>(leftMode)
  const lastRawRef = useRef<number | null>(null)
  const draggingLeftRef = useRef(false)
  const draggingRightRef = useRef(false)
  const rightBaseWidthRef = useRef(sizes.right)
  rightBaseWidthRef.current = sizes.right

  const applyFrame = useCallback((lW: number, lG: number, rW: number, rG: number) => {
    const panes = panesRef.current
    if (!panes) return
    const safeLW = Math.max(0, lW)
    const safeLG = Math.max(0, lG)
    const safeRW = Math.max(0, rW)
    const safeRG = Math.max(0, rG)
    panes.style.gridTemplateColumns = `${safeLW.toFixed(2)}px ${safeLG.toFixed(2)}px minmax(0, 1fr) ${safeRG.toFixed(2)}px ${safeRW.toFixed(2)}px`
    const railProgress = clamp((minLeft - safeLW) / (minLeft - LEFT_RAIL), 0, 1)
    const rightProgress = clamp(safeRW / Math.max(1, rightBaseWidthRef.current), 0, 1)
    panes.style.setProperty('--rail-progress', railProgress.toFixed(4))
    panes.style.setProperty('--right-progress', rightProgress.toFixed(4))
  }, [minLeft])

  const kickSpring = useCallback(() => {
    const st = springRef.current
    if (prefersReducedMotion()) {
      cancelAnimationFrame(st.raf)
      st.raf = 0
      st.width = st.target
      st.gap = st.targetGap
      st.velocity = 0
      st.rWidth = st.rTarget
      st.rGap = st.rTargetGap
      st.rVelocity = 0
      applyFrame(st.width, st.gap, st.rWidth, st.rGap)
      return
    }
    if (st.raf) return
    st.lastTime = performance.now()
    const tick = (now: number) => {
      const dt = Math.min((now - st.lastTime) / 1000, 0.05)
      st.lastTime = now

      // Left column damped spring
      const lForce = -st.stiffness * (st.width - st.target)
      const lDamper = -st.damping * st.velocity
      st.velocity += (lForce + lDamper) * dt
      st.width += st.velocity * dt
      st.gap += (st.targetGap - st.gap) * Math.min(1, dt * 16)

      // Right column damped spring
      const rForce = -st.rStiffness * (st.rWidth - st.rTarget)
      const rDamper = -st.rDamping * st.rVelocity
      st.rVelocity += (rForce + rDamper) * dt
      st.rWidth += st.rVelocity * dt
      st.rGap += (st.rTargetGap - st.rGap) * Math.min(1, dt * 16)

      const settledL = Math.abs(st.width - st.target) < 0.15 && Math.abs(st.velocity) < 0.5 && Math.abs(st.gap - st.targetGap) < 0.1
      const settledR = Math.abs(st.rWidth - st.rTarget) < 0.15 && Math.abs(st.rVelocity) < 0.5 && Math.abs(st.rGap - st.rTargetGap) < 0.1

      if (settledL) {
        st.width = st.target
        st.gap = st.targetGap
        st.velocity = 0
      }
      if (settledR) {
        st.rWidth = st.rTarget
        st.rGap = st.rTargetGap
        st.rVelocity = 0
      }

      applyFrame(st.width, st.gap, st.rWidth, st.rGap)

      if (settledL && settledR) {
        st.raf = 0
        return
      }
      st.raf = requestAnimationFrame(tick)
    }
    st.raf = requestAnimationFrame(tick)
  }, [applyFrame])

  const setLeftTarget = useCallback((width: number, leftGap: number, stiffness = 320, damping = 24) => {
    const st = springRef.current
    st.target = width
    st.targetGap = leftGap
    st.stiffness = stiffness
    st.damping = damping
    kickSpring()
  }, [kickSpring])

  const setRightTarget = useCallback((width: number, rightGap: number, stiffness = 320, damping = 27) => {
    const st = springRef.current
    st.rTarget = width
    st.rTargetGap = rightGap
    st.rStiffness = stiffness
    st.rDamping = damping
    kickSpring()
  }, [kickSpring])

  // Sync left spring whenever mode/viewport changes outside an active left drag.
  useEffect(() => {
    if (draggingLeftRef.current) return
    if (!ready) {
      const st = springRef.current
      st.width = targetLeftWidth
      st.gap = targetLeftGap
      st.target = targetLeftWidth
      st.targetGap = targetLeftGap
      st.velocity = 0
      applyFrame(st.width, st.gap, st.rWidth, st.rGap)
      return
    }
    setLeftTarget(targetLeftWidth, targetLeftGap, 320, 26)
  }, [targetLeftWidth, targetLeftGap, ready, applyFrame, setLeftTarget])

  // Sync right spring whenever rightOpen/width changes outside an active right drag.
  useEffect(() => {
    if (draggingRightRef.current) return
    if (!ready) {
      const st = springRef.current
      st.rWidth = targetRightWidth
      st.rGap = targetRightGap
      st.rTarget = targetRightWidth
      st.rTargetGap = targetRightGap
      st.rVelocity = 0
      applyFrame(st.width, st.gap, st.rWidth, st.rGap)
      return
    }
    // Slight tighter damping on close so it glides decisively back out to the right edge.
    setRightTarget(targetRightWidth, targetRightGap, rightOpen ? 320 : 340, rightOpen ? 27 : 31)
  }, [targetRightWidth, targetRightGap, rightOpen, ready, applyFrame, setRightTarget])

  useEffect(() => () => {
    cancelAnimationFrame(springRef.current.raf)
    springRef.current.raf = 0
  }, [])

  useEffect(() => {
    onRightWidthChange?.(sizes.right)
  }, [sizes.right, onRightWidthChange])

  useEffect(() => {
    let second = 0
    const first = requestAnimationFrame(() => {
      second = requestAnimationFrame(() => setReady(true))
    })
    return () => {
      cancelAnimationFrame(first)
      cancelAnimationFrame(second)
    }
  }, [])

  function handleExpandLeft() {
    if (autoFolded) {
      onToggleRight()
      return
    }
    onLeftModeChange('expanded')
  }

  function handleLeftRawDrag(raw: number) {
    lastRawRef.current = raw
    if (dragModeRef.current === 'expanded') {
      if (raw >= minLeft) {
        setTugging(false)
        setLeftTarget(clamp(raw, minLeft, maxLeft), gap, 620, 44)
      } else if (raw >= LEFT_SNAP_IN) {
        setTugging(true)
        const resisted = minLeft - (minLeft - raw) * 0.35
        setLeftTarget(resisted, gap, 460, 34)
      } else {
        dragModeRef.current = 'rail'
        setTugging(false)
        onLeftModeChange('rail')
        setLeftTarget(LEFT_RAIL, gap, 320, 24)
      }
    } else {
      if (raw <= LEFT_SNAP_OUT) {
        setTugging(raw > LEFT_RAIL + 14)
        const tug = LEFT_RAIL + clamp((raw - LEFT_RAIL) * 0.12, -3, 12)
        setLeftTarget(tug, gap, 480, 32)
      } else {
        dragModeRef.current = 'expanded'
        setTugging(false)
        const nextW = clamp(Math.round(raw), minLeft, maxLeft)
        setPreferred(prev => ({ ...prev, left: nextW }))
        onLeftModeChange('expanded')
        setLeftTarget(nextW, gap, 320, 24)
      }
    }
  }

  function handleLeftDragStart() {
    draggingLeftRef.current = true
    dragModeRef.current = effectiveLeftMode === 'rail' ? 'rail' : 'expanded'
    lastRawRef.current = springRef.current.width
    setDragging(true)
  }

  function handleLeftDragEnd() {
    draggingLeftRef.current = false
    setTugging(false)
    setDragging(false)
    const raw = lastRawRef.current
    lastRawRef.current = null
    if (dragModeRef.current === 'rail') {
      setLeftTarget(LEFT_RAIL, gap, 320, 24)
    } else {
      const rest = raw !== null && raw >= minLeft ? clamp(Math.round(raw), minLeft, maxLeft) : sizes.left
      setPreferred(prev => ({ ...prev, left: rest }))
      setLeftTarget(rest, gap, 320, 24)
    }
  }

  function renderDivider(side: Side) {
    const isOpen = side === 'left' ? effectiveLeftOpen : rightOpen
    if (!isOpen) return <div aria-hidden="true" />
    if (side === 'left') {
      return (
        <Divider
          side="left"
          width={effectiveLeftWidth}
          min={LEFT_RAIL}
          max={maxLeft}
          tugging={tugging}
          onDragStart={handleLeftDragStart}
          onDragEnd={handleLeftDragEnd}
          onRawResize={handleLeftRawDrag}
          onReset={() => {
            setPreferred(prev => ({ ...prev, left: undefined }))
            onLeftModeChange('expanded')
            setLeftTarget(LEFT_DEFAULT, gap, 320, 24)
          }}
          onKeyResize={next => {
            if (next < LEFT_SNAP_IN) {
              onLeftModeChange('rail')
            } else {
              onLeftModeChange('expanded')
              setPreferred(prev => ({ ...prev, left: clamp(next, minLeft, maxLeft) }))
            }
          }}
        />
      )
    }
    return (
      <Divider
        side="right"
        width={sizes.right}
        min={minRight}
        max={maxRight}
        onDragStart={() => {
          draggingRightRef.current = true
          setDragging(true)
        }}
        onDragEnd={() => {
          draggingRightRef.current = false
          setDragging(false)
        }}
        onRawResize={raw => {
          const nextW = clamp(Math.round(raw), minRight, maxRight)
          setPreferred(prev => ({ ...prev, right: nextW }))
          setRightTarget(nextW, gap, 620, 44)
        }}
        onReset={() => {
          setPreferred(prev => ({ ...prev, right: undefined }))
          setRightTarget(sizes.defaultRight, gap, 320, 27)
        }}
        onKeyResize={next => setPreferred(prev => ({ ...prev, right: clamp(next, minRight, maxRight) }))}
      />
    )
  }

  const initialColumns = [
    `${targetLeftWidth}px`,
    `${targetLeftGap}px`,
    'minmax(0, 1fr)',
    `${targetRightGap}px`,
    `${targetRightWidth}px`,
  ].join(' ')
  const initialRailProgress = clamp((minLeft - targetLeftWidth) / (minLeft - LEFT_RAIL), 0, 1)
  const initialRightProgress = clamp(targetRightWidth / Math.max(1, sizes.right), 0, 1)

  return (
    <div
      className={s.shell}
      data-ready={ready}
      style={{ '--gap': `${gap}px` } as CSSProperties}
    >
      <div
        ref={panesRef}
        className={s.panes}
        data-dragging={dragging}
        data-auto-folded={autoFolded}
        data-left-mode={effectiveLeftMode}
        style={{
          gridTemplateColumns: initialColumns,
          '--rail-progress': initialRailProgress,
          '--right-progress': initialRightProgress,
        } as CSSProperties}
      >
        <aside id="left" aria-label="左栏导航" className={s.leftSlot} inert={!effectiveLeftOpen}>
          <div className={s.paneInner}>
            {left}
          </div>
        </aside>

        {renderDivider('left')}

        <main aria-label="主聊工作区" className={s.centerCard}>
          {!effectiveLeftOpen && (
            <button
              type="button"
              className={`tone-focus ${s.expandLeftBtn}`}
              title={autoFolded ? '展开左栏（自动收起右卡）' : '展开左栏 (Ctrl+\\)'}
              aria-label="展开左栏"
              aria-expanded={false}
              aria-controls="left"
              onClick={handleExpandLeft}
            >
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6"
                strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                {paths.sidebar.map(({ d }) => <path key={d} d={d} />)}
              </svg>
            </button>
          )}
          {children}
        </main>

        {renderDivider('right')}

        <aside id="right" aria-label="右侧卡片槽" className={s.rightSlot} inert={!rightOpen}>
          <div className={s.rightInner} style={{ width: sizes.right }}>
            {right}
          </div>
        </aside>
      </div>
    </div>
  )
}

type DividerProps = {
  side: Side
  width: number
  min: number
  max: number
  tugging?: boolean
  onRawResize: (raw: number) => void
  onKeyResize: (next: number) => void
  onReset: () => void
  onDragStart: () => void
  onDragEnd: () => void
}

function Divider({
  side,
  width,
  min,
  max,
  tugging = false,
  onRawResize,
  onKeyResize,
  onReset,
  onDragStart,
  onDragEnd,
}: DividerProps) {
  const drag = useRef<{ x: number; width: number } | null>(null)
  const onDragEndRef = useRef(onDragEnd)
  onDragEndRef.current = onDragEnd
  useEffect(() => () => { if (drag.current) onDragEndRef.current() }, [])
  const direction = side === 'left' ? 1 : -1

  return (
    <div
      role="separator"
      tabIndex={0}
      aria-orientation="vertical"
      className={`tone-focus ${s.divider}`}
      data-tugging={tugging ? 'true' : undefined}
      aria-label={side === 'left' ? '调整左栏宽度' : '调整右栏宽度'}
      aria-controls={side}
      aria-valuenow={width}
      aria-valuemin={min}
      aria-valuemax={max}
      title={side === 'left' ? '拖动调宽（拉窄磁吸成图标栏），双击复原' : '拖动调宽，双击复原'}
      onPointerDown={event => {
        if (event.button !== 0 || !event.isPrimary) return
        event.preventDefault()
        event.currentTarget.setPointerCapture(event.pointerId)
        drag.current = { x: event.clientX, width }
        onDragStart()
      }}
      onPointerMove={event => {
        if (!drag.current || !event.currentTarget.hasPointerCapture(event.pointerId)) return
        const raw = drag.current.width + direction * (event.clientX - drag.current.x)
        onRawResize(raw)
      }}
      onLostPointerCapture={() => {
        if (!drag.current) return
        drag.current = null
        onDragEnd()
      }}
      onDoubleClick={onReset}
      onKeyDown={event => {
        const step = direction * (event.shiftKey ? 64 : 16)
        const keys: Record<string, number> = {
          ArrowLeft: width - step,
          ArrowRight: width + step,
          Home: min,
          End: max,
        }
        if (!Object.hasOwn(keys, event.key)) return
        event.preventDefault()
        onKeyResize(keys[event.key])
      }}
    />
  )
}
