import { useEffect, useRef, useState } from 'react'
import icons from '../../../apps/desktop/assets/kubai-line-icons.json'
import {
  WORKTREE_STATUS_LABEL,
  type Bot,
  type WorktreeSession,
} from './demoData'
import mioAvatar from './mio-avatar.jpg'
import { BotIcon } from './Sidebar'
import s from './WorktreeSwitcher.module.css'

type Props = {
  selected: string
  activeBot: Bot | null
  activeWorktree: WorktreeSession | null
  onSelect: (id: string) => void
  rightOpen: boolean
  onToggleRight: () => void
}

function Icon({ name, className }: { name: keyof typeof icons; className?: string }) {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6"
      strokeLinecap="round" strokeLinejoin="round" className={className} aria-hidden="true">
      {icons[name].map(({ d }) => <path key={d} d={d} />)}
    </svg>
  )
}

export function SessionCapsule({
  selected,
  activeBot,
  activeWorktree,
  onSelect,
  rightOpen,
  onToggleRight,
}: Props) {
  const [open, setOpen] = useState(false)
  const wrapRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    setOpen(false)
  }, [selected])

  useEffect(() => {
    if (!open) return
    function onPointerDown(event: PointerEvent) {
      if (wrapRef.current && !wrapRef.current.contains(event.target as Node)) {
        setOpen(false)
      }
    }
    function onKeyDown(event: KeyboardEvent) {
      if (event.key === 'Escape') {
        event.stopPropagation()
        setOpen(false)
      }
    }
    document.addEventListener('pointerdown', onPointerDown)
    document.addEventListener('keydown', onKeyDown, true)
    return () => {
      document.removeEventListener('pointerdown', onPointerDown)
      document.removeEventListener('keydown', onKeyDown, true)
    }
  }, [open])

  const hasWorktrees = Boolean(activeBot && activeBot.sessions.length > 0)
  const identityName = activeBot ? activeBot.name : 'Mio'

  return (
    <div ref={wrapRef} className={s.capsuleWrap}>
      <div className={s.capsule} data-right-open={rightOpen}>
        <button
          type="button"
          className={`tone-focus ${s.identityBtn}`}
          title={rightOpen ? '收起右侧卡片槽' : '展开右侧卡片槽'}
          aria-label={rightOpen ? '收起右侧卡片槽' : '展开右侧卡片槽'}
          aria-expanded={rightOpen}
          aria-controls="right"
          onClick={() => {
            setOpen(false)
            onToggleRight()
          }}
        >
          <span className={s.avatarWrap} aria-hidden="true">
            {activeBot ? (
              <BotIcon kind={activeBot.avatar} size={20} />
            ) : (
              <img src={mioAvatar} alt="" draggable={false} className={s.avatarImg} />
            )}
          </span>
          <span className={s.identityLabel}>{identityName}</span>
        </button>

        {hasWorktrees && activeBot && (
          <>
            <span className={s.pillSep} aria-hidden="true" />
            <button
              type="button"
              className={`tone-focus ${s.worktreeBtn}`}
              aria-haspopup="listbox"
              aria-expanded={open}
              aria-label="切换工作树"
              onClick={() => setOpen(v => !v)}
            >
              {activeWorktree ? (
                <span className={s.sessionWrap}>
                  <span className={s.dot} data-state={activeWorktree.state} aria-hidden="true" />
                  <span className={s.sessionLabel}>{activeWorktree.title}</span>
                </span>
              ) : (
                <span className={s.sessionLabel}>主聊</span>
              )}
              <Icon name="chevron-down" className={s.chevron} />
            </button>
          </>
        )}
      </div>

      {open && hasWorktrees && activeBot && (
        <div className={`linear-scroll ${s.popover}`} role="listbox" aria-label={`${activeBot.name} 工作树会话`}>
          <button
            type="button"
            role="option"
            aria-selected={selected === `bot:${activeBot.id}`}
            className={`tone-focus ${s.option}`}
            onClick={() => {
              onSelect(`bot:${activeBot.id}`)
              setOpen(false)
            }}
          >
            <Icon name="message-square" className={s.optionIcon} />
            <span className={s.optionMain}>
              <span className={s.optionTitle}>{activeBot.name} · 主聊</span>
              <span className={s.optionMeta}>与 {activeBot.name} 直接对话</span>
            </span>
            {selected === `bot:${activeBot.id}` && <Icon name="check" className={s.check} />}
          </button>

          <div className={s.popDivider} role="separator" />
          <div className={s.groupHead}>
            <Icon name="git-branch" className={s.groupIcon} />
            <span>工作树会话</span>
          </div>

          {activeBot.sessions.map(session => {
            const id = `tree:${session.id}`
            const isSelected = selected === id
            return (
              <button
                key={session.id}
                type="button"
                role="option"
                aria-selected={isSelected}
                className={`tone-focus ${s.option}`}
                onClick={() => {
                  onSelect(id)
                  setOpen(false)
                }}
              >
                <Icon name="git-branch" className={s.optionIcon} />
                <span className={s.optionMain}>
                  <span className={s.optionTitle}>{session.title}</span>
                  <span className={s.optionBranch}>{session.branch}</span>
                </span>
                <span className={s.optionState} data-state={session.state}>
                  {WORKTREE_STATUS_LABEL[session.state]}
                </span>
              </button>
            )
          })}
        </div>
      )}
    </div>
  )
}
