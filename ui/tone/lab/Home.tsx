import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { CardSlot, FILES_CARD, REGISTERED_CARDS } from './CardSlot'
import { ChatCard } from './ChatCard'
import { CommandPalette, NewBotModal, type PaletteItem } from './CommandPalette'
import {
  INITIAL_BOTS,
  INITIAL_MESSAGES,
  MODELS,
  WORKTREE_STATUS_LABEL,
  type Bot,
  type ChatMessage,
  type ThinkingLevel,
  type WorktreeSession,
} from './demoData'
import {
  INITIAL_WORKSPACES,
  collectDirPaths,
  findFirstFile,
  formatBytes,
  insertNode,
  removeNodeByPath,
  updateFileContent,
  type BotFileWorkspace,
  type FsNode,
} from './fileData'
import { RIGHT_DEFAULT, type LeftMode } from './layout'
import { Sidebar } from './Sidebar'
import { Workspace } from './Workspace'

const LEFT_MODE_KEY = 'mio.lab.linear.leftMode'

function readSavedLeftMode(): LeftMode {
  try {
    const raw = localStorage.getItem(LEFT_MODE_KEY)
    if (raw === 'rail' || raw === 'hidden' || raw === 'expanded') return raw
    return 'expanded'
  } catch {
    return 'expanded'
  }
}

function nowTimeLabel() {
  const d = new Date()
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
}

function initialSelectedFiles(): Record<string, string | null> {
  const out: Record<string, string | null> = {}
  for (const [id, ws] of Object.entries(INITIAL_WORKSPACES)) {
    out[id] = findFirstFile(ws.nodes)?.path ?? null
  }
  return out
}

function initialExpandedDirs(): Record<string, string[]> {
  const out: Record<string, string[]> = {}
  for (const [id, ws] of Object.entries(INITIAL_WORKSPACES)) {
    out[id] = collectDirPaths(ws.nodes)
  }
  return out
}

type UndoEntry = {
  ownerId: string
  parentPath: string | null
  node: FsNode
}

export default function Home() {
  const [leftMode, setLeftMode] = useState<LeftMode>(readSavedLeftMode)
  const [rightOpen, setRightOpen] = useState(false)
  const [activeCardId, setActiveCardId] = useState<string | null>(null)
  const [slotWidth, setSlotWidth] = useState(RIGHT_DEFAULT)
  const [bots, setBots] = useState<Bot[]>(INITIAL_BOTS)
  const [selected, setSelected] = useState('mio')
  const [drafts, setDrafts] = useState<Record<string, string>>({})
  const [messages, setMessages] = useState<Record<string, ChatMessage[]>>(INITIAL_MESSAGES)
  const [model, setModel] = useState(MODELS[0].id)
  const [thinking, setThinking] = useState<ThinkingLevel>('medium')
  const [paletteOpen, setPaletteOpen] = useState(false)
  const [newBotOpen, setNewBotOpen] = useState(false)

  // Independent file workspace state per owner ('mio' or Bot id)
  const [workspaces, setWorkspaces] = useState<Record<string, BotFileWorkspace>>(INITIAL_WORKSPACES)
  const [selectedFileByOwner, setSelectedFileByOwner] = useState<Record<string, string | null>>(initialSelectedFiles)
  const [expandedDirsByOwner, setExpandedDirsByOwner] = useState<Record<string, string[]>>(initialExpandedDirs)
  const [undoEntry, setUndoEntry] = useState<UndoEntry | null>(null)
  const undoTimerRef = useRef<number | null>(null)

  useEffect(() => {
    try {
      localStorage.setItem(LEFT_MODE_KEY, leftMode)
    } catch {
      // Ignore storage write errors.
    }
  }, [leftMode])

  useEffect(() => () => {
    if (undoTimerRef.current !== null) window.clearTimeout(undoTimerRef.current)
  }, [])

  const toggleRightSlot = useCallback(() => {
    setRightOpen(prev => {
      if (!prev) {
        setActiveCardId(null)
        return true
      }
      return false
    })
  }, [])

  const openCard = useCallback((cardId: string) => {
    setActiveCardId(cardId)
    setRightOpen(true)
  }, [])

  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      const mod = event.ctrlKey || event.metaKey
      if (mod && event.key.toLowerCase() === 'k') {
        event.preventDefault()
        setPaletteOpen(v => !v)
        return
      }
      if (mod && event.key === '\\') {
        event.preventDefault()
        setLeftMode(prev => (prev === 'expanded' ? 'hidden' : 'expanded'))
        return
      }
      if (event.key === 'Escape' && !paletteOpen && !newBotOpen && rightOpen) {
        if (activeCardId !== null) {
          setActiveCardId(null)
        } else {
          setRightOpen(false)
        }
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [paletteOpen, newBotOpen, rightOpen, activeCardId])

  const { activeBot, activeWorktree, sessionTitle, ownerId } = useMemo<{
    activeBot: Bot | null
    activeWorktree: WorktreeSession | null
    sessionTitle: string
    ownerId: string
  }>(() => {
    if (selected.startsWith('bot:')) {
      const bot = bots.find(b => b.id === selected.slice(4)) ?? null
      return {
        activeBot: bot,
        activeWorktree: null,
        sessionTitle: bot?.name ?? 'Mio',
        ownerId: bot?.id ?? 'mio',
      }
    }
    if (selected.startsWith('tree:')) {
      const wtId = selected.slice(5)
      for (const bot of bots) {
        const session = bot.sessions.find(s => s.id === wtId)
        if (session) {
          return {
            activeBot: bot,
            activeWorktree: session,
            sessionTitle: `${bot.name} / ${session.title}`,
            ownerId: bot.id,
          }
        }
      }
    }
    return { activeBot: null, activeWorktree: null, sessionTitle: 'Mio', ownerId: 'mio' }
  }, [selected, bots])

  const activeWorkspace = useMemo<BotFileWorkspace>(() => {
    return (
      workspaces[ownerId] ?? {
        ownerId,
        label: activeBot?.name ?? 'Mio',
        rootPath: activeBot?.rootHint ?? null,
        nodes: [],
      }
    )
  }, [workspaces, ownerId, activeBot])

  const handleSelectFilePath = useCallback((path: string | null) => {
    setSelectedFileByOwner(prev => ({ ...prev, [ownerId]: path }))
  }, [ownerId])

  const handleToggleDir = useCallback((dirPath: string) => {
    setExpandedDirsByOwner(prev => {
      const current = prev[ownerId] ?? []
      const exists = current.includes(dirPath)
      return {
        ...prev,
        [ownerId]: exists ? current.filter(p => p !== dirPath) : [...current, dirPath],
      }
    })
  }, [ownerId])

  const handleCreateNode = useCallback((parentDirPath: string | null, kind: 'file' | 'dir', name: string) => {
    const newPath = parentDirPath ? `${parentDirPath}/${name}` : name
    const starter = kind === 'file' ? (name.toLowerCase().endsWith('.md') ? `# ${name.replace(/\.md$/i, '')}\n\n` : '') : undefined
    const node: FsNode = kind === 'dir'
      ? { id: `${ownerId}:${newPath}`, name, path: newPath, kind: 'dir', updatedAt: '刚刚', children: [] }
      : {
          id: `${ownerId}:${newPath}`,
          name,
          path: newPath,
          kind: 'file',
          updatedAt: '刚刚',
          size: formatBytes(starter ?? ''),
          mark: 'A',
          content: starter ?? '',
        }

    setWorkspaces(prev => {
      const current = prev[ownerId] ?? {
        ownerId,
        label: activeBot?.name ?? 'Mio',
        rootPath: activeBot?.rootHint ?? `E:/demo/${ownerId}`,
        nodes: [],
      }
      return {
        ...prev,
        [ownerId]: { ...current, nodes: insertNode(current.nodes, parentDirPath, node) },
      }
    })

    if (kind === 'dir') {
      setExpandedDirsByOwner(prev => {
        const cur = prev[ownerId] ?? []
        return { ...prev, [ownerId]: cur.includes(newPath) ? cur : [...cur, newPath] }
      })
    } else {
      setSelectedFileByOwner(prev => ({ ...prev, [ownerId]: newPath }))
    }
  }, [ownerId, activeBot])

  const handleSaveFile = useCallback((path: string, content: string) => {
    setWorkspaces(prev => {
      const current = prev[ownerId]
      if (!current) return prev
      return {
        ...prev,
        [ownerId]: { ...current, nodes: updateFileContent(current.nodes, path, content) },
      }
    })
  }, [ownerId])

  const handleDeleteNode = useCallback((path: string) => {
    setWorkspaces(prev => {
      const current = prev[ownerId]
      if (!current) return prev
      const { next, removed, parentPath } = removeNodeByPath(current.nodes, path)
      if (!removed) return prev

      if (undoTimerRef.current !== null) window.clearTimeout(undoTimerRef.current)
      setUndoEntry({ ownerId, parentPath, node: removed })
      undoTimerRef.current = window.setTimeout(() => {
        setUndoEntry(null)
        undoTimerRef.current = null
      }, 6000)

      setSelectedFileByOwner(selPrev => {
        const sel = selPrev[ownerId]
        if (sel && (sel === path || sel.startsWith(`${path}/`))) {
          return { ...selPrev, [ownerId]: findFirstFile(next)?.path ?? null }
        }
        return selPrev
      })

      return {
        ...prev,
        [ownerId]: { ...current, nodes: next },
      }
    })
  }, [ownerId])

  const handleUndoDelete = useCallback(() => {
    if (!undoEntry) return
    if (undoTimerRef.current !== null) {
      window.clearTimeout(undoTimerRef.current)
      undoTimerRef.current = null
    }
    const { ownerId: targetOwner, parentPath, node } = undoEntry
    setWorkspaces(prev => {
      const current = prev[targetOwner]
      if (!current) return prev
      return {
        ...prev,
        [targetOwner]: { ...current, nodes: insertNode(current.nodes, parentPath, node) },
      }
    })
    if (node.kind === 'file') {
      setSelectedFileByOwner(prev => ({ ...prev, [targetOwner]: node.path }))
    }
    setUndoEntry(null)
  }, [undoEntry])

  const handleBindRoot = useCallback((rootPath: string) => {
    setWorkspaces(prev => {
      const current = prev[ownerId] ?? {
        ownerId,
        label: activeBot?.name ?? 'Mio',
        rootPath: null,
        nodes: [],
      }
      return {
        ...prev,
        [ownerId]: { ...current, rootPath },
      }
    })
  }, [ownerId, activeBot])

  const handleInsertReference = useCallback((path: string) => {
    setDrafts(prev => {
      const current = prev[selected] ?? ''
      const spacer = current && !current.endsWith(' ') && !current.endsWith('\n') ? ' ' : ''
      return { ...prev, [selected]: `${current}${spacer}@${path} ` }
    })
  }, [selected])

  const handleSend = useCallback((text: string) => {
    const time = nowTimeLabel()
    const userMsg: ChatMessage = { id: `u-${Date.now()}`, role: 'user', text, timestamp: time }
    const replyMsg: ChatMessage = {
      id: `a-${Date.now() + 1}`,
      role: 'assistant',
      text: `收到：“${text}”。当前为 Linear Inset 基础原型，后续需要哪块能力再按需挂载。`,
      timestamp: time,
    }
    setMessages(prev => ({
      ...prev,
      [selected]: [...(prev[selected] ?? []), userMsg, replyMsg],
    }))
  }, [selected])

  const handleCreateBot = useCallback(({ name, rootHint }: { name: string; rootHint: string }) => {
    const id = `custom-${Date.now()}`
    const bot: Bot = { id, name, avatar: 'blocks', rootHint: rootHint || undefined, sessions: [] }
    setBots(prev => [...prev, bot])
    setWorkspaces(prev => ({
      ...prev,
      [id]: {
        ownerId: id,
        label: name,
        rootPath: rootHint || null,
        nodes: [],
      },
    }))
    setSelectedFileByOwner(prev => ({ ...prev, [id]: null }))
    setExpandedDirsByOwner(prev => ({ ...prev, [id]: [] }))
    setMessages(prev => ({
      ...prev,
      [`bot:${id}`]: [{
        id: `init-${id}`,
        role: 'assistant',
        text: `${name} 已创建（本地原型联系人）。${rootHint ? `目录提示：${rootHint}` : '未绑定目录也可先聊。'}`,
        timestamp: nowTimeLabel(),
      }],
    }))
    setSelected(`bot:${id}`)
  }, [])

  const paletteItems = useMemo<PaletteItem[]>(() => [
    { id: 'mio', group: '联系人', label: 'Mio 主聊', icon: 'message-square', onSelect: () => setSelected('mio') },
    ...bots.map(bot => ({
      id: `bot:${bot.id}`,
      group: '工程 Bot',
      label: bot.name,
      hint: bot.sessions.length ? `${bot.sessions.length} 会话` : '空闲',
      icon: 'cpu' as const,
      onSelect: () => setSelected(`bot:${bot.id}`),
    })),
    ...bots.flatMap(bot =>
      bot.sessions.map(session => ({
        id: `tree:${session.id}`,
        group: '工作树',
        label: `${bot.name} / ${session.title}`,
        hint: WORKTREE_STATUS_LABEL[session.state],
        icon: 'git-branch' as const,
        onSelect: () => setSelected(`tree:${session.id}`),
      })),
    ),
    {
      id: 'act:hub',
      group: '布局',
      label: rightOpen ? '收起右侧卡片入口' : '打开右侧卡片入口',
      icon: 'layout-grid',
      onSelect: toggleRightSlot,
    },
    {
      id: 'act:files',
      group: '卡片',
      label: '打开：文件',
      icon: 'folder',
      onSelect: () => openCard(FILES_CARD.id),
    },
    {
      id: 'act:left',
      group: '布局',
      label: leftMode === 'expanded' ? '收起左栏' : '展开左栏',
      hint: 'Ctrl \\',
      icon: 'sidebar',
      onSelect: () => setLeftMode(prev => (prev === 'expanded' ? 'hidden' : 'expanded')),
    },
    { id: 'act:new-bot', group: '操作', label: '新建工程 Bot', icon: 'plus', onSelect: () => setNewBotOpen(true) },
  ], [bots, rightOpen, leftMode, toggleRightSlot, openCard])

  return (
    <>
      <Workspace
        leftMode={leftMode}
        onLeftModeChange={setLeftMode}
        rightOpen={rightOpen}
        onToggleRight={toggleRightSlot}
        onRightWidthChange={setSlotWidth}
        left={
          <Sidebar
            bots={bots}
            selected={selected}
            onSelect={setSelected}
            rail={leftMode === 'rail'}
            onToggleLeft={() => setLeftMode(prev => (prev === 'expanded' ? 'hidden' : 'expanded'))}
            onNewBot={() => setNewBotOpen(true)}
            onOpenPalette={() => setPaletteOpen(true)}
          />
        }
        right={
          <CardSlot
            cards={REGISTERED_CARDS}
            activeCardId={activeCardId}
            onSelectCard={setActiveCardId}
            ctx={{
              onClose: () => setRightOpen(false),
              ownerLabel: activeBot?.name ?? 'Mio',
              sessionId: selected,
              sessionTitle,
              slotWidth,
              workspace: activeWorkspace,
              activeBranch: activeWorktree?.branch ?? null,
              files: {
                selectedPath: selectedFileByOwner[ownerId] ?? null,
                expandedDirs: expandedDirsByOwner[ownerId] ?? [],
                onSelectPath: handleSelectFilePath,
                onToggleDir: handleToggleDir,
                onCreateNode: handleCreateNode,
                onSaveFile: handleSaveFile,
                onDeleteNode: handleDeleteNode,
                onUndoDelete: undoEntry && undoEntry.ownerId === ownerId ? handleUndoDelete : undefined,
                undoLabel: undoEntry && undoEntry.ownerId === ownerId ? undoEntry.node.name : null,
                onBindRoot: handleBindRoot,
                onInsertReference: handleInsertReference,
              },
            }}
          />
        }
      >
        <ChatCard
          selected={selected}
          activeBot={activeBot}
          activeWorktree={activeWorktree}
          messages={messages[selected] ?? []}
          draft={drafts[selected] ?? ''}
          onDraftChange={text => setDrafts(prev => ({ ...prev, [selected]: text }))}
          onSend={handleSend}
          onSelectSession={setSelected}
          model={model}
          thinking={thinking}
          onModelChange={setModel}
          onThinkingChange={setThinking}
          rightOpen={rightOpen}
          onOpenCard={openCard}
          onToggleRight={toggleRightSlot}
        />
      </Workspace>

      <CommandPalette open={paletteOpen} onClose={() => setPaletteOpen(false)} items={paletteItems} />
      <NewBotModal open={newBotOpen} onClose={() => setNewBotOpen(false)} onCreate={handleCreateBot} />
    </>
  )
}
