import icons from '../../../apps/desktop/assets/kubai-line-icons.json'
import mioAvatar from './mio-avatar.jpg'
import { botBadgeSummary, type Bot, type BotAvatarKind } from './demoData'
import s from './Sidebar.module.css'

export function BotIcon({ kind, size = 20 }: { kind: BotAvatarKind; size?: number }) {
  return (
    <span
      className={s.botAvatar}
      data-kind={kind}
      style={{ width: size, height: size, borderRadius: Math.max(5, Math.round(size * 0.28)) }}
      aria-hidden="true"
    >
      {kind === 'mix' ? (
        <svg width={Math.round(size * 0.54)} height={Math.round(size * 0.54)} viewBox="0 0 24 24" fill="none"
          stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
          {icons.activity.map(({ d }) => <path key={d} d={d} />)}
        </svg>
      ) : (
        <svg width={size} height={size} viewBox="0 0 40 40" fill="currentColor">
          {kind === 'blocks' && <>
            <circle cx="10" cy="13" r="5.5" /><circle cx="30" cy="13" r="5.5" />
            <ellipse cx="20" cy="22" rx="13.5" ry="11.5" />
          </>}
          {kind === 'views' && <>
            <ellipse cx="14" cy="13" rx="4" ry="9.5" transform="rotate(-12 14 13)" />
            <ellipse cx="26" cy="13" rx="4" ry="9.5" transform="rotate(12 26 13)" />
            <ellipse cx="20" cy="24" rx="12.5" ry="10" />
          </>}
          {kind === 'rrin' && <>
            <path d="M7 21 6 6Q12 8 16 13Q20 12 24 13Q28 8 34 6L33 21 36 25Q29 32 20 34Q11 32 4 25Z" />
          </>}
        </svg>
      )}
    </span>
  )
}

type Props = {
  bots: Bot[]
  selected: string
  onSelect: (id: string) => void
  rail?: boolean
  onToggleLeft: () => void
  onNewBot: () => void
  onOpenPalette: () => void
}

function isBotActive(selected: string, bot: Bot): boolean {
  if (selected === `bot:${bot.id}`) return true
  if (selected.startsWith('tree:')) {
    const wt = selected.slice(5)
    return bot.sessions.some(item => item.id === wt)
  }
  return false
}

export function Sidebar({
  bots,
  selected,
  onSelect,
  rail = false,
  onToggleLeft,
  onNewBot,
  onOpenPalette,
}: Props) {
  const utilityButtons = (
    <>
      <button
        type="button"
        className={`tone-focus ${s.toolBtn}`}
        title="新建 Bot"
        aria-label="新建 Bot"
        onClick={onNewBot}
      >
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6"
          strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
          {icons.plus.map(({ d }) => <path key={d} d={d} />)}
        </svg>
      </button>
      <button
        type="button"
        className={`tone-focus ${s.toolBtn}`}
        title="命令面板 (Ctrl+K)"
        aria-label="搜索或运行命令"
        onClick={onOpenPalette}
      >
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6"
          strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
          {icons.search.map(({ d }) => <path key={d} d={d} />)}
        </svg>
      </button>
    </>
  )

  return (
    <nav className={s.sidebar} data-rail={rail} aria-label="工作台导航">
      <div className={s.toolbar} aria-label="侧栏操作">
        <button
          type="button"
          className={`tone-focus ${s.toolBtn} ${s.leadBtn}`}
          title={rail ? '展开左栏 (Ctrl+\\)' : '收起左栏 (Ctrl+\\)'}
          aria-label={rail ? '展开左栏' : '收起左栏'}
          aria-expanded={!rail}
          aria-controls="left"
          onClick={onToggleLeft}
        >
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6"
            strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
            {icons.sidebar.map(({ d }) => <path key={d} d={d} />)}
          </svg>
        </button>

        <div className={s.toolbarRight} inert={rail}>
          {utilityButtons}
        </div>
      </div>

      <button
        type="button"
        className={`tone-focus ${s.mioRow}`}
        data-session="mio"
        title="Mio · 待命"
        aria-label="Mio · 待命"
        aria-current={selected === 'mio' ? 'page' : undefined}
        onClick={() => onSelect('mio')}
      >
        <span className={s.mioAvatarWrap} aria-hidden="true">
          <img src={mioAvatar} alt="" draggable={false} className={s.mioImg} />
          <span className={s.onlineDot} />
        </span>
        <span className={s.fadeText}>
          <span className={s.mioName}>Mio</span>
          <span className={s.mioHint}>待命</span>
        </span>
      </button>

      <div className={`linear-scroll ${s.botList}`} role="list" aria-label="Bot 列表">
        {bots.map(bot => {
          const active = isBotActive(selected, bot)
          const badge = botBadgeSummary(bot)
          const tooltip = badge ? `${bot.name} · ${badge.text}` : bot.name
          return (
            <button
              key={bot.id}
              type="button"
              role="listitem"
              className={`tone-focus ${s.botRow}`}
              data-session={`bot:${bot.id}`}
              title={tooltip}
              aria-label={tooltip}
              aria-current={active ? 'page' : undefined}
              onClick={() => onSelect(`bot:${bot.id}`)}
            >
              <span className={s.botAvatarWrap} aria-hidden="true">
                <BotIcon kind={bot.avatar} size={34} />
                {badge && <span className={s.railStatusDot} data-tone={badge.tone} />}
              </span>
              <span className={s.fadeText}>
                <span className={s.botName}>{bot.name}</span>
                {badge && (
                  <span className={`tone-tabular ${s.statusPill}`} data-tone={badge.tone}>
                    <span className={s.statusDot} data-tone={badge.tone} aria-hidden="true" />
                    <span>{badge.text}</span>
                  </span>
                )}
              </span>
            </button>
          )
        })}
      </div>

      <div className={s.railFooter} aria-label="快捷操作" inert={!rail}>
        {utilityButtons}
      </div>
    </nav>
  )
}
