import { useEffect, useMemo, useRef, useState } from 'react'
import icons from '../../../apps/desktop/assets/kubai-line-icons.json'
import s from './CommandPalette.module.css'

export type PaletteItem = {
  id: string
  group: string
  label: string
  hint?: string
  icon: keyof typeof icons
  onSelect: () => void
}

function Icon({ name, className }: { name: keyof typeof icons; className?: string }) {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6"
      strokeLinecap="round" strokeLinejoin="round" className={className} aria-hidden="true">
      {icons[name].map(({ d }) => <path key={d} d={d} />)}
    </svg>
  )
}

export function CommandPalette({
  open,
  onClose,
  items,
}: {
  open: boolean
  onClose: () => void
  items: PaletteItem[]
}) {
  const [query, setQuery] = useState('')
  const [activeIndex, setActiveIndex] = useState(0)
  const inputRef = useRef<HTMLInputElement>(null)

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase()
    if (!q) return items
    return items.filter(item =>
      item.label.toLowerCase().includes(q) ||
      item.group.toLowerCase().includes(q) ||
      (item.hint ?? '').toLowerCase().includes(q),
    )
  }, [items, query])

  useEffect(() => {
    if (!open) return
    setQuery('')
    setActiveIndex(0)
    const id = requestAnimationFrame(() => inputRef.current?.focus())
    return () => cancelAnimationFrame(id)
  }, [open])

  useEffect(() => {
    if (activeIndex >= filtered.length) setActiveIndex(0)
  }, [filtered.length, activeIndex])

  if (!open) return null

  return (
    <div
      className={s.backdrop}
      onPointerDown={event => {
        if (event.target === event.currentTarget) onClose()
      }}
    >
      <div
        className={s.dialog}
        role="dialog"
        aria-modal="true"
        aria-label="命令面板"
        onKeyDown={event => {
          if (event.key === 'Escape') {
            event.preventDefault()
            event.stopPropagation()
            onClose()
          } else if (event.key === 'ArrowDown') {
            event.preventDefault()
            setActiveIndex(i => (filtered.length ? (i + 1) % filtered.length : 0))
          } else if (event.key === 'ArrowUp') {
            event.preventDefault()
            setActiveIndex(i => (filtered.length ? (i - 1 + filtered.length) % filtered.length : 0))
          } else if (event.key === 'Enter' && filtered[activeIndex]) {
            event.preventDefault()
            filtered[activeIndex].onSelect()
            onClose()
          }
        }}
      >
        <div className={s.searchRow}>
          <Icon name="search" className={s.searchIcon} />
          <input
            ref={inputRef}
            type="text"
            className={s.searchInput}
            placeholder="跳转会话、打开卡片或执行命令…"
            value={query}
            onChange={event => {
              setQuery(event.target.value)
              setActiveIndex(0)
            }}
          />
          <button type="button" className={`tone-focus ${s.closeBtn}`} aria-label="关闭" onClick={onClose}>
            <Icon name="x" className={s.smallIcon} />
          </button>
        </div>

        <div className={`linear-scroll ${s.list}`} role="listbox" aria-label="命令列表">
          {filtered.length === 0 ? (
            <div className={s.empty}>没有匹配结果</div>
          ) : (
            filtered.map((item, idx) => (
              <button
                key={item.id}
                type="button"
                role="option"
                aria-selected={idx === activeIndex}
                className={s.item}
                onPointerEnter={() => setActiveIndex(idx)}
                onClick={() => {
                  item.onSelect()
                  onClose()
                }}
              >
                <Icon name={item.icon} className={s.itemIcon} />
                <span className={s.itemLabel}>{item.label}</span>
                <span className={s.itemMeta}>{item.hint ?? item.group}</span>
              </button>
            ))
          )}
        </div>
      </div>
    </div>
  )
}

export function NewBotModal({
  open,
  onClose,
  onCreate,
}: {
  open: boolean
  onClose: () => void
  onCreate: (payload: { name: string; rootHint: string }) => void
}) {
  const [name, setName] = useState('')
  const [rootHint, setRootHint] = useState('')
  const inputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    if (!open) return
    setName('')
    setRootHint('')
    const id = requestAnimationFrame(() => inputRef.current?.focus())
    return () => cancelAnimationFrame(id)
  }, [open])

  if (!open) return null

  function submit() {
    const trimmed = name.trim()
    if (!trimmed) return
    onCreate({ name: trimmed, rootHint: rootHint.trim() })
    onClose()
  }

  return (
    <div
      className={s.backdrop}
      onPointerDown={event => {
        if (event.target === event.currentTarget) onClose()
      }}
    >
      <div
        className={`${s.dialog} ${s.modal}`}
        role="dialog"
        aria-modal="true"
        aria-label="新建 Bot"
        onKeyDown={event => {
          if (event.key === 'Escape') {
            event.preventDefault()
            event.stopPropagation()
            onClose()
          }
        }}
      >
        <div className={s.modalHead}>
          <h2 className={s.modalTitle}>新建工程 Bot</h2>
          <button type="button" className={`tone-focus ${s.closeBtn}`} aria-label="关闭" onClick={onClose}>
            <Icon name="x" className={s.smallIcon} />
          </button>
        </div>

        <label className={s.field}>
          <span className={s.fieldLabel}>名称</span>
          <input
            ref={inputRef}
            type="text"
            className={s.textInput}
            placeholder="例如：MyProject"
            value={name}
            onChange={event => setName(event.target.value)}
            onKeyDown={event => {
              if (event.key === 'Enter') {
                event.preventDefault()
                submit()
              }
            }}
          />
        </label>

        <label className={s.field}>
          <span className={s.fieldLabel}>工作目录（可选）</span>
          <input
            type="text"
            className={s.textInput}
            placeholder="例如：E:/demo/my-project"
            value={rootHint}
            onChange={event => setRootHint(event.target.value)}
            onKeyDown={event => {
              if (event.key === 'Enter') {
                event.preventDefault()
                submit()
              }
            }}
          />
        </label>

        <div className={s.modalFoot}>
          <button type="button" className={`tone-focus ${s.cancelBtn}`} onClick={onClose}>取消</button>
          <button type="button" className={`tone-focus ${s.submitBtn}`} disabled={!name.trim()} onClick={submit}>
            创建
          </button>
        </div>
      </div>
    </div>
  )
}
