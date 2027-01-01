import { useEffect, useRef, useState, useSyncExternalStore, type ReactNode } from 'react'
import paths from '../../../apps/desktop/assets/kubai-line-icons.json'
import { clamp, layout, type Side, type Widths } from './layout'
import s from './Workspace.module.css'

function subscribe(notify: () => void) {
  window.addEventListener('resize', notify)
  return () => window.removeEventListener('resize', notify)
}

type Props = { canvas?: ReactNode; left?: ReactNode; children?: ReactNode; right?: ReactNode }

export function Workspace({ canvas, children, left, right }: Props) {
  const viewport = useSyncExternalStore(subscribe, () => window.innerWidth)
  const [open, setOpen] = useState({ left: true, right: true })
  const [preferred, setPreferred] = useState<Widths>({})
  const [dragging, setDragging] = useState(false)
  const sizes = layout(viewport, preferred)
  const { gap, min, max } = sizes

  function toggle(side: Side) {
    const icon = side === 'left' ? 'sidebar' : 'panel-right'
    const label = (open[side] ? '收起' : '展开') + (side === 'left' ? '左栏' : '右栏')
    return (
      <button type="button" className="tone-btn tone-focus" data-size="icon" data-variant="ghost"
        title={label} aria-label={label} aria-expanded={open[side]} aria-controls={side}
        onClick={() => setOpen(prev => ({ ...prev, [side]: !prev[side] }))}>
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeLinecap="round" aria-hidden="true">
          {paths[icon].map(({ d }) => <path key={d} d={d} />)}
        </svg>
      </button>
    )
  }

  function handle(side: Side) {
    if (!open[side]) return <div />
    return <Divider side={side} width={sizes[side]} min={min} max={max}
      onDrag={setDragging} onResize={value => setPreferred(prev => ({ ...prev, [side]: value }))} />
  }
  const columns = [open.left ? sizes.left : 0, open.left ? gap : 0, null,
    open.right ? gap : 0, open.right ? sizes.right : 0]
  return (
    <div className={s.page} style={{ padding: gap, rowGap: gap }}>
      <div className={s.canvas}>{canvas}</div>
      <header className={s.bar}>
        {toggle('left')}
        <strong>Mio</strong>
        {toggle('right')}
      </header>
      <div className={s.panes} data-dragging={dragging}
        style={{ gridTemplateColumns: columns.map(n => n === null ? 'minmax(0, 1fr)' : n + 'px').join(' ') }}>
        <aside id="left" aria-label="左栏" className={s.surface} inert={!open.left}>{left}</aside>
        {handle('left')}
        <main aria-label="中栏" className={s.surface}>{children}</main>
        {handle('right')}
        <aside id="right" aria-label="右栏" className={s.surface} inert={!open.right}>{right}</aside>
      </div>
    </div>
  )
}

type DividerProps = {
  side: Side; width: number; min: number; max: number
  onResize: (width?: number) => void
  onDrag: (active: boolean) => void
}
function Divider({ side, width, min, max, onResize, onDrag }: DividerProps) {
  const drag = useRef<{ x: number; width: number } | null>(null)
  useEffect(() => () => { if (drag.current) onDrag(false) }, [onDrag])
  const direction = side === 'left' ? 1 : -1
  return (
    <div role="separator" tabIndex={0} aria-orientation="vertical" className={'tone-focus ' + s.divider}
      aria-label={side === 'left' ? '调整左栏宽度' : '调整右栏宽度'} aria-controls={side}
      aria-valuenow={width} aria-valuemin={min} aria-valuemax={max} title="拖动调宽，双击复原"
      onPointerDown={event => {
        if (event.button !== 0 || !event.isPrimary) return
        event.preventDefault()
        event.currentTarget.setPointerCapture(event.pointerId)
        drag.current = { x: event.clientX, width }
        onDrag(true)
      }}
      onPointerMove={event => {
        if (!drag.current || !event.currentTarget.hasPointerCapture(event.pointerId)) return
        const next = drag.current.width + direction * (event.clientX - drag.current.x)
        onResize(clamp(Math.round(next), min, max))
      }}
      onLostPointerCapture={() => { drag.current = null; onDrag(false) }}
      onDoubleClick={() => onResize()}
      onKeyDown={event => {
        const step = direction * (event.shiftKey ? 64 : 16)
        const keys: Record<string, number> = { ArrowLeft: width - step, ArrowRight: width + step, Home: min, End: max }
        if (!Object.hasOwn(keys, event.key)) return
        event.preventDefault()
        onResize(clamp(keys[event.key], min, max))
      }} />
  )
}
