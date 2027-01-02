import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import icons from '../../../apps/desktop/assets/kubai-line-icons.json'
import {
  MODELS,
  THINKING_LABELS,
  type Bot,
  type ChatMessage,
  type ThinkingLevel,
  type WorktreeSession,
} from './demoData'
import { SessionCapsule } from './WorktreeSwitcher'
import s from './ChatCard.module.css'

type Props = {
  selected: string
  activeBot: Bot | null
  activeWorktree: WorktreeSession | null
  messages: ChatMessage[]
  draft: string
  onDraftChange: (value: string) => void
  onSend: (text: string) => void
  onSelectSession: (id: string) => void
  model: string
  thinking: ThinkingLevel
  onModelChange: (modelId: string) => void
  onThinkingChange: (level: ThinkingLevel) => void
  rightOpen: boolean
  onOpenCard: (cardId: string) => void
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

function useClickOutside<T extends HTMLElement>(open: boolean, onClose: () => void) {
  const ref = useRef<T>(null)
  useEffect(() => {
    if (!open) return
    function onPointerDown(event: PointerEvent) {
      if (ref.current && !ref.current.contains(event.target as Node)) {
        onClose()
      }
    }
    function onKeyDown(event: KeyboardEvent) {
      if (event.key === 'Escape') {
        event.stopPropagation()
        onClose()
      }
    }
    document.addEventListener('pointerdown', onPointerDown)
    document.addEventListener('keydown', onKeyDown, true)
    return () => {
      document.removeEventListener('pointerdown', onPointerDown)
      document.removeEventListener('keydown', onKeyDown, true)
    }
  }, [open, onClose])
  return ref
}

const CONTEXT_USED = 48.2
const CONTEXT_MAX = 128
const CONTEXT_PCT = Math.round((CONTEXT_USED / CONTEXT_MAX) * 100)
const RING_R = 6
const RING_C = 2 * Math.PI * RING_R
const RING_OFFSET = RING_C * (1 - CONTEXT_PCT / 100)

export function ChatCard({
  selected,
  activeBot,
  activeWorktree,
  messages,
  draft,
  onDraftChange,
  onSend,
  onSelectSession,
  model,
  thinking,
  onModelChange,
  onThinkingChange,
  rightOpen,
  onOpenCard,
  onToggleRight,
}: Props) {
  const [modelOpen, setModelOpen] = useState(false)
  const [usageOpen, setUsageOpen] = useState(false)
  const composingRef = useRef(false)
  const textareaRef = useRef<HTMLTextAreaElement>(null)
  const scrollRef = useRef<HTMLDivElement>(null)

  const modelRef = useClickOutside<HTMLDivElement>(modelOpen, () => setModelOpen(false))
  const usageRef = useClickOutside<HTMLDivElement>(usageOpen, () => setUsageOpen(false))

  const activeModel = MODELS.find(m => m.id === model) ?? MODELS[0]
  const headerTitle = activeBot
    ? activeWorktree
      ? `${activeBot.name} · ${activeWorktree.title}`
      : activeBot.name
    : 'Mio'

  // Auto-grow textarea up to 160px inside the card.
  useLayoutEffect(() => {
    const el = textareaRef.current
    if (!el) return
    el.style.height = 'auto'
    el.style.height = `${Math.min(el.scrollHeight, 160)}px`
  }, [draft])

  // Keep latest message in view when switching session or appending.
  useLayoutEffect(() => {
    const area = scrollRef.current
    if (!area) return
    area.scrollTop = area.scrollHeight
  }, [selected, messages.length])

  function submit() {
    if (composingRef.current || !draft.trim()) return
    onSend(draft.trim())
    onDraftChange('')
    textareaRef.current?.focus({ preventScroll: true })
  }

  return (
    <section className={s.card} aria-label={`${headerTitle} 对话`}>
      <SessionCapsule
        selected={selected}
        activeBot={activeBot}
        activeWorktree={activeWorktree}
        onSelect={onSelectSession}
        rightOpen={rightOpen}
        onToggleRight={onToggleRight}
      />

      <div ref={scrollRef} className={`linear-scroll ${s.threadWrap}`} role="log" aria-label="对话记录">
        <div className={s.thread}>
          {messages.length === 0 ? (
            <div className={s.empty}>还没有消息，输入内容开始和 {headerTitle} 对话。</div>
          ) : (
            messages.map(msg => (
              <article key={msg.id} className={s.msg} data-role={msg.role}>
                {msg.role === 'user' ? (
                  <div className={s.userBubble}>{msg.text}</div>
                ) : (
                  <div className={s.assistantBlock}>
                    <div className={s.byline}>
                      <span>{headerTitle}</span>
                      <span className={`tone-tabular ${s.time}`}>{msg.timestamp}</span>
                    </div>
                    <p className={s.prose}>{msg.text}</p>
                    {msg.tool && (
                      <button
                        type="button"
                        className={`tone-focus ${s.toolRow}`}
                        onClick={() => msg.tool?.openCardId && onOpenCard(msg.tool.openCardId)}
                      >
                        <span className={s.toolDot} data-status={msg.tool.status} aria-hidden="true" />
                        <span className={s.toolName}>{msg.tool.name}</span>
                        <span className={s.toolDetail}>{msg.tool.detail}</span>
                        <Icon name="arrow-up-right" className={s.toolArrow} />
                      </button>
                    )}
                  </div>
                )}
              </article>
            ))
          )}
        </div>
      </div>

      <div className={s.composerArea}>
        <div className={s.composerBox}>
          <textarea
            ref={textareaRef}
            className={s.textarea}
            rows={1}
            value={draft}
            placeholder={`给 ${activeWorktree ? `${activeBot?.name} · ${activeWorktree.title}` : headerTitle} 发消息…`}
            aria-label="输入消息"
            onChange={event => onDraftChange(event.target.value)}
            onCompositionStart={() => { composingRef.current = true }}
            onCompositionEnd={() => { composingRef.current = false }}
            onKeyDown={event => {
              if (event.key === 'Enter' && !event.shiftKey && !composingRef.current) {
                event.preventDefault()
                submit()
              }
            }}
          />

          <div className={s.composerBar}>
            <div ref={modelRef} className={s.anchor}>
              <button
                type="button"
                className={`tone-focus ${s.toolTrigger}`}
                aria-haspopup="menu"
                aria-expanded={modelOpen}
                onClick={() => {
                  setUsageOpen(false)
                  setModelOpen(v => !v)
                }}
              >
                <span className={s.modelLabel}>{activeModel.label}</span>
                <span className={s.modelEffort}>{THINKING_LABELS[thinking]}</span>
                <Icon name="chevron-down" className={s.tinyChevron} />
              </button>

              {modelOpen && (
                <div className={`${s.popover} ${s.popoverUp}`} data-align="left" role="menu" aria-label="选择模型与思考等级">
                  <div className={s.popGroupLabel}>模型</div>
                  {MODELS.map(item => (
                    <button
                      key={item.id}
                      type="button"
                      role="menuitemradio"
                      aria-checked={item.id === model}
                      className={`tone-focus ${s.option}`}
                      onClick={() => {
                        onModelChange(item.id)
                        setModelOpen(false)
                      }}
                    >
                      <span className={s.optionMain}>
                        <span className={s.optionTitle}>{item.label}</span>
                        <span className={s.optionMeta}>{item.vendor} · {item.contextWindow}</span>
                      </span>
                      {item.id === model && <Icon name="check" className={s.check} />}
                    </button>
                  ))}
                  <div className={s.popDivider} role="separator" />
                  <div className={s.effortRow} role="group" aria-label="思考等级">
                    <span className={s.effortLabel}>思考</span>
                    {(['low', 'medium', 'high'] as const).map(level => (
                      <button
                        key={level}
                        type="button"
                        aria-pressed={thinking === level}
                        className={`tone-focus ${s.effortBtn}`}
                        onClick={() => onThinkingChange(level)}
                      >
                        {THINKING_LABELS[level]}
                      </button>
                    ))}
                  </div>
                </div>
              )}
            </div>

            <div className={s.composerRight}>
              <div ref={usageRef} className={s.anchor}>
                <button
                  type="button"
                  className={`tone-focus tone-tabular ${s.usageTrigger}`}
                  aria-haspopup="dialog"
                  aria-expanded={usageOpen}
                  aria-label={`上下文用量 ${CONTEXT_PCT}%`}
                  onClick={() => {
                    setModelOpen(false)
                    setUsageOpen(v => !v)
                  }}
                >
                  <svg width="16" height="16" viewBox="0 0 16 16" className={s.ring} aria-hidden="true">
                    <circle cx="8" cy="8" r={RING_R} fill="none" stroke="currentColor" strokeOpacity="0.16" strokeWidth="1.8" />
                    <circle
                      cx="8"
                      cy="8"
                      r={RING_R}
                      fill="none"
                      stroke="currentColor"
                      strokeWidth="1.8"
                      strokeDasharray={RING_C}
                      strokeDashoffset={RING_OFFSET}
                      strokeLinecap="round"
                    />
                  </svg>
                  <span>{CONTEXT_PCT}%</span>
                </button>

                {usageOpen && (
                  <div className={`${s.popover} ${s.popoverUp} ${s.usagePop}`} data-align="right" role="dialog" aria-label="上下文用量">
                    <div className={s.usageHead}>
                      <span>上下文用量</span>
                      <span className="tone-tabular">{CONTEXT_USED}k / {CONTEXT_MAX}k</span>
                    </div>
                    <div className={s.usageTrack} aria-hidden="true">
                      <span className={s.usageFill} style={{ width: `${CONTEXT_PCT}%` }} />
                    </div>
                    <div className={s.usageNote}>演示数值 · 接入真实运行时后同步</div>
                  </div>
                )}
              </div>

              <button
                type="button"
                className={`tone-focus ${s.sendBtn}`}
                disabled={!draft.trim()}
                title="发送 (Enter)"
                aria-label="发送消息"
                onClick={submit}
              >
                <Icon name="arrow-up" className={s.sendIcon} />
              </button>
            </div>
          </div>
        </div>
      </div>
    </section>
  )
}
