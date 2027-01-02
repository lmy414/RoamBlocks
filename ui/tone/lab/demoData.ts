export type BotAvatarKind = 'blocks' | 'views' | 'rrin' | 'mix'

export type WorktreeState = 'running' | 'review' | 'confirmation' | 'rework'

export const WORKTREE_STATUS_LABEL: Record<WorktreeState, string> = {
  running: '进行中',
  review: '待审查',
  confirmation: '待确认',
  rework: '返工',
}

export type WorktreeSession = {
  id: string
  title: string
  branch: string
  state: WorktreeState
  updatedAt: string
}

export type Bot = {
  id: string
  name: string
  avatar: BotAvatarKind
  rootHint?: string
  sessions: WorktreeSession[]
}

export type MessageToolChip = {
  name: string
  detail: string
  status: 'done' | 'running'
  openCardId?: string
}

export type ChatMessage = {
  id: string
  role: 'user' | 'assistant'
  text: string
  timestamp: string
  tool?: MessageToolChip
}

export type ThinkingLevel = 'low' | 'medium' | 'high'

export const THINKING_LABELS: Record<ThinkingLevel, string> = {
  low: '低',
  medium: '中',
  high: '高',
}

export type ModelOption = {
  id: string
  label: string
  vendor: string
  contextWindow: string
}

export const MODELS: ModelOption[] = [
  { id: 'claude-sonnet-4.5', label: 'Claude Sonnet 4.5', vendor: 'Anthropic', contextWindow: '200k' },
  { id: 'gemini-3-pro', label: 'Gemini 3 Pro', vendor: 'Google', contextWindow: '1M' },
  { id: 'deepseek-r1', label: 'DeepSeek R1', vendor: 'DeepSeek', contextWindow: '128k' },
  { id: 'minimax-m2', label: 'MiniMax M2', vendor: 'MiniMax', contextWindow: '128k' },
]

export const INITIAL_BOTS: Bot[] = [
  {
    id: 'blocks',
    name: 'RoamBlocks',
    avatar: 'blocks',
    rootHint: 'E:/demo/roamblocks',
    sessions: [
      { id: 'blocks/inset', title: 'Linear Inset 骨架', branch: 'feat/linear-shell', state: 'running', updatedAt: '刚刚' },
      { id: 'blocks/drafts', title: '会话草稿隔离', branch: 'fix/draft-persist', state: 'review', updatedAt: '12 分钟前' },
    ],
  },
  {
    id: 'views',
    name: '三视库',
    avatar: 'views',
    rootHint: 'E:/demo/three-views',
    sessions: [
      { id: 'views/export', title: '优化三视图导出', branch: 'feat/export-layout', state: 'confirmation', updatedAt: '4 分钟前' },
    ],
  },
  {
    id: 'rrin',
    name: 'Rrin',
    avatar: 'rrin',
    rootHint: 'E:/demo/rrin',
    sessions: [],
  },
  {
    id: 'mix',
    name: 'Mix',
    avatar: 'mix',
    rootHint: 'E:/demo/mix-audio',
    sessions: [
      { id: 'mix/preset', title: '确认混音预设', branch: 'feat/mix-preset', state: 'confirmation', updatedAt: '6 分钟前' },
      { id: 'mix/pop', title: '修复淡入爆音', branch: 'fix/fade-in-pop', state: 'rework', updatedAt: '18 分钟前' },
      { id: 'mix/dsp', title: '音频处理重构', branch: 'refactor/dsp-core', state: 'running', updatedAt: '25 分钟前' },
    ],
  },
]

export const INITIAL_MESSAGES: Record<string, ChatMessage[]> = {
  mio: [
    {
      id: 'mio-1',
      role: 'user',
      text: '周末想去看看「山海之间」，顺便把工作台的卡片骨架先理顺。',
      timestamp: '00:42',
    },
    {
      id: 'mio-2',
      role: 'assistant',
      text: '好。先把日常工作台保持在安静的两段式：左边是 Mio 和单行工程 Bot，中间是一体式主聊卡。\n\n右侧功能卡先只留一个可插拔槽位，以后你用到哪块功能，再让我单独把那张卡做进来。',
      timestamp: '00:42',
      tool: {
        name: '文件工作区',
        detail: 'Mio 独立文件夹 · 点击展开浏览',
        status: 'done',
        openCardId: 'files',
      },
    },
    {
      id: 'mio-3',
      role: 'user',
      text: '如果我在 1024px 的半屏窗口里打开右侧卡片呢？',
      timestamp: '00:43',
    },
    {
      id: 'mio-4',
      role: 'assistant',
      text: '主聊卡最小宽度锁在 320px。空间不够时会自动临时收起左栏，绝不挤压正文；关掉右侧卡片后，如果左栏是被自动收起的，会自动恢复。',
      timestamp: '00:43',
    },
  ],
  'bot:blocks': [
    {
      id: 'b-blocks-1',
      role: 'assistant',
      text: 'RoamBlocks 当前有 2 个工作树会话在推进，可以通过上方标题栏的会话切换器一键进入。',
      timestamp: '00:38',
      tool: {
        name: '项目文件区',
        detail: 'E:/demo/roamblocks · 点击浏览文件',
        status: 'running',
        openCardId: 'files',
      },
    },
  ],
  'tree:blocks/inset': [
    {
      id: 't-blocks-inset-1',
      role: 'user',
      text: '确认下 Linear Inset 的暗色和浅色对比度。',
      timestamp: '00:39',
    },
    {
      id: 't-blocks-inset-2',
      role: 'assistant',
      text: '暗色使用 #0a0a0b 底板 + #171719 卡片表面 + 8% 白细线；浅色使用温灰底板 + 纯白卡片表面 + 8% 黑细线。静态元素零阴影，仅浮层带柔影。',
      timestamp: '00:39',
    },
  ],
  'tree:blocks/drafts': [
    {
      id: 't-blocks-drafts-1',
      role: 'assistant',
      text: '切换联系人或工作树时，每个会话保留独立草稿，互不覆盖。',
      timestamp: '00:31',
    },
  ],
  'bot:views': [
    {
      id: 'b-views-1',
      role: 'assistant',
      text: '三视库有 1 个导出调整会话等待确认，点击上方切换器即可查看详情。',
      timestamp: '00:34',
    },
  ],
  'tree:views/export': [
    {
      id: 't-views-export-1',
      role: 'assistant',
      text: '已统一正/侧/背三视图导出边距，等待你最终确认。',
      timestamp: '00:35',
      tool: {
        name: '项目文件区',
        detail: 'E:/demo/three-views · 点击浏览文件',
        status: 'done',
        openCardId: 'files',
      },
    },
  ],
  'bot:rrin': [
    {
      id: 'b-rrin-1',
      role: 'assistant',
      text: 'Rrin 目前空闲，没有运行中的工作树会话。有想法可以直接聊。',
      timestamp: '00:20',
    },
  ],
  'bot:mix': [
    {
      id: 'b-mix-1',
      role: 'assistant',
      text: 'Mix 当前有 3 个并行会话（1 待确认、1 返工、1 进行中）。点上方会话切换器可以快速跳进任意分支。',
      timestamp: '00:40',
    },
  ],
  'tree:mix/preset': [
    {
      id: 't-mix-preset-1',
      role: 'assistant',
      text: '默认混音预设已收敛到 3 档：人声优先、均衡、低频增强，待确认。',
      timestamp: '00:36',
    },
  ],
  'tree:mix/pop': [
    {
      id: 't-mix-pop-1',
      role: 'assistant',
      text: '已定位淡入首帧零交叉缺失，正在第 2 轮返工中。',
      timestamp: '00:26',
    },
  ],
  'tree:mix/dsp': [
    {
      id: 't-mix-dsp-1',
      role: 'assistant',
      text: 'DSP 缓冲链路拆分为独立模块，正在跑回归测试。',
      timestamp: '00:18',
    },
  ],
}

export function botBadgeSummary(bot: Bot): { text: string; tone: 'warning' | 'danger' | 'info' } | null {
  const confirmation = bot.sessions.filter(s => s.state === 'confirmation').length
  if (confirmation > 0) return { text: `${confirmation} 待确认`, tone: 'warning' }
  const rework = bot.sessions.filter(s => s.state === 'rework').length
  if (rework > 0) return { text: `${rework} 返工`, tone: 'danger' }
  const running = bot.sessions.some(s => s.state === 'running' || s.state === 'review')
  if (running) return { text: '进行中', tone: 'info' }
  return null
}
