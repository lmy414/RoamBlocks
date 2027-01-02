import { useRef, type ReactNode } from 'react'
import icons from '../../../apps/desktop/assets/kubai-line-icons.json'
import { countFiles, countMarkedFiles, type BotFileWorkspace } from './fileData'
import { FilesCard, type FilesCardProps } from './FilesCard'
import s from './CardSlot.module.css'

export type CardIconName = keyof typeof icons

export type CardBadge = {
  text: string
  tone: 'info' | 'warning' | 'danger'
}

export type CardSlotContext = {
  onClose: () => void
  ownerLabel: string
  sessionId: string
  sessionTitle: string
  slotWidth: number
  workspace?: BotFileWorkspace
  activeBranch?: string | null
  files?: Omit<FilesCardProps, 'workspace' | 'activeBranch'>
}

export type CardDefinition = {
  id: string
  title: string
  icon: CardIconName
  subtitle?: string | ((ctx: CardSlotContext) => string | undefined)
  summary: (ctx: CardSlotContext) => string
  badge?: (ctx: CardSlotContext) => CardBadge | null
  flush?: boolean
  render: (ctx: CardSlotContext) => ReactNode
}

function Icon({ name, className }: { name: CardIconName; className?: string }) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
      strokeLinecap="round"
      strokeLinejoin="round"
      className={className}
      aria-hidden="true"
    >
      {icons[name].map(({ d }) => (
        <path key={d} d={d} />
      ))}
    </svg>
  )
}

export const FILES_CARD: CardDefinition = {
  id: 'files',
  title: '文件',
  icon: 'folder',
  flush: true,
  subtitle: ctx => {
    if (!ctx.workspace) return undefined
    if (!ctx.workspace.rootPath) return `${ctx.workspace.label} · 未关联目录`
    return `${ctx.workspace.label} · ${ctx.workspace.rootPath}`
  },
  summary: ctx => {
    const ws = ctx.workspace
    if (!ws || !ws.rootPath) return '未关联文件夹'
    const folder = ws.rootPath.split('/').filter(Boolean).pop() ?? ws.rootPath
    const total = countFiles(ws.nodes)
    const marked = countMarkedFiles(ws.nodes)
    if (marked > 0) return `${folder} · ${total} 个文件 · ${marked} 处改动`
    return `${folder} · ${total} 个文件`
  },
  render: ctx => {
    if (!ctx.workspace || !ctx.files) return null
    return (
      <FilesCard
        workspace={ctx.workspace}
        activeBranch={ctx.activeBranch}
        {...ctx.files}
      />
    )
  },
}

export const REGISTERED_CARDS: CardDefinition[] = [FILES_CARD]

type Props = {
  cards: CardDefinition[]
  activeCardId: string | null
  onSelectCard: (cardId: string | null) => void
  ctx: CardSlotContext
}

export function CardSlot({ cards, activeCardId, onSelectCard, ctx }: Props) {
  const activeCard = activeCardId ? cards.find(c => c.id === activeCardId) ?? null : null
  const lastCardRef = useRef<CardDefinition | null>(activeCard ?? cards[0] ?? null)
  if (activeCard) lastCardRef.current = activeCard
  const renderedCard = activeCard ?? lastCardRef.current
  const rawSubtitle = renderedCard?.subtitle
  const subtitleText = typeof rawSubtitle === 'function' ? rawSubtitle(ctx) : rawSubtitle

  return (
    <section className={s.slotCard} aria-label={activeCard ? activeCard.title : '卡片入口'}>
      <div className={s.slotStage}>
        <div className={s.slotTrack} data-view={activeCard ? 'card' : 'hub'}>
          <div className={s.slotPane} data-pane="hub" inert={Boolean(activeCard)}>
            <header className={s.header}>
              <span className={s.iconWrap}>
                <Icon name="layout-grid" />
              </span>
              <span className={s.title}>卡片</span>
              <span className={s.subtitle} title={ctx.ownerLabel}>
                {ctx.ownerLabel}
              </span>
              <button
                type="button"
                className={`tone-focus ${s.closeBtn}`}
                title="收起右栏 (Esc)"
                aria-label="收起右栏"
                onClick={ctx.onClose}
              >
                <Icon name="x" />
              </button>
            </header>

            <div className={`linear-scroll ${s.hubBody}`}>
              <div className={s.hubGrid} role="list" aria-label="可用卡片">
                {cards.map(card => {
                  const summary = card.summary(ctx)
                  const badge = card.badge?.(ctx) ?? null
                  return (
                    <button
                      key={card.id}
                      type="button"
                      role="listitem"
                      data-card-id={card.id}
                      className={`tone-focus ${s.hubItem}`}
                      onClick={() => onSelectCard(card.id)}
                    >
                      <span className={s.hubIconTile}>
                        <Icon name={card.icon} />
                      </span>
                      <span className={s.hubText}>
                        <span className={s.hubTitleRow}>
                          <span className={s.hubTitle}>{card.title}</span>
                          {badge && (
                            <span className={`tone-tabular ${s.hubBadge}`} data-tone={badge.tone}>
                              {badge.text}
                            </span>
                          )}
                        </span>
                        <span className={`tone-tabular ${s.hubSummary}`} title={summary}>
                          {summary}
                        </span>
                      </span>
                      <Icon name="chevron-right" className={s.hubChevron} />
                    </button>
                  )
                })}
              </div>
              <p className={s.hubHint}>
                后续新增功能卡按 CardDefinition 注册后，会自动出现在这里。
              </p>
            </div>
          </div>

          <div className={s.slotPane} data-pane="card" inert={!activeCard}>
            <header className={s.header} data-has-back="true">
              <button
                type="button"
                className={`tone-focus ${s.backBtn}`}
                title="返回卡片入口 (Esc)"
                aria-label="返回卡片入口"
                onClick={() => onSelectCard(null)}
              >
                <Icon name="arrow-left" />
              </button>
              {renderedCard && (
                <>
                  <span className={s.iconWrap}>
                    <Icon name={renderedCard.icon} />
                  </span>
                  <span className={s.title}>{renderedCard.title}</span>
                  {subtitleText && (
                    <span className={s.subtitle} title={subtitleText}>
                      {subtitleText}
                    </span>
                  )}
                </>
              )}
              <button
                type="button"
                className={`tone-focus ${s.closeBtn}`}
                title="收起右栏"
                aria-label="收起右栏"
                onClick={ctx.onClose}
              >
                <Icon name="x" />
              </button>
            </header>
            <div
              className={renderedCard?.flush ? s.body : `linear-scroll ${s.body}`}
              data-flush={renderedCard?.flush ? 'true' : undefined}
            >
              {renderedCard?.render(ctx)}
            </div>
          </div>
        </div>
      </div>
    </section>
  )
}
