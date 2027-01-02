export type FileGitMark = 'M' | 'A'

export type FsNode = {
  id: string
  name: string
  path: string
  kind: 'dir' | 'file'
  updatedAt: string
  size?: string
  mark?: FileGitMark
  content?: string
  children?: FsNode[]
}

export type BotFileWorkspace = {
  ownerId: string
  label: string
  rootPath: string | null
  nodes: FsNode[]
}

export function formatBytes(text: string): string {
  const bytes = new Blob([text]).size
  if (bytes < 1024) return `${bytes} B`
  return `${(bytes / 1024).toFixed(1)} KB`
}

function file(
  owner: string,
  path: string,
  content: string,
  updatedAt: string,
  mark?: FileGitMark,
): FsNode {
  const name = path.split('/').pop() ?? path
  return {
    id: `${owner}:${path}`,
    name,
    path,
    kind: 'file',
    updatedAt,
    size: formatBytes(content),
    mark,
    content,
  }
}

function dir(owner: string, path: string, children: FsNode[], updatedAt = '今天'): FsNode {
  const name = path.split('/').pop() ?? path
  return {
    id: `${owner}:${path}`,
    name,
    path,
    kind: 'dir',
    updatedAt,
    children,
  }
}

export const INITIAL_WORKSPACES: Record<string, BotFileWorkspace> = {
  mio: {
    ownerId: 'mio',
    label: 'Mio',
    rootPath: 'E:/demo/mio-workspace',
    nodes: [
      dir('mio', 'notes', [
        file(
          'mio',
          'notes/山海之间周末计划.md',
          `# 山海之间周末计划

- 周六上午出发，先看海岸线展厅
- 午饭后去二楼声音装置区
- 顺便拍几组光线与材质参考图

## 回来后待整理

- 把喜欢的卡片留白比例记入工作台备忘
- 挑 2 张低对比暗色参考图对照 Tone UI`,
          '刚刚',
        ),
        file(
          'mio',
          'notes/工作台设计备忘.md',
          `# 工作台设计备忘

## 当前骨架

- 左栏：Mio + 单行工程 Bot（可磁吸成 60px 图标轨）
- 中栏：一体式主聊卡，最小保底宽度 320px
- 右栏：可插拔卡片槽位，首期接入 Bot 独立文件区

## 视觉约束

- 暗色中性灰黑阶，静态元素零阴影，仅浮层带柔影
- 同一层卡片用留白和 1px 细线区分，不套娃`,
          '12 分钟前',
        ),
      ]),
      dir('mio', 'templates', [
        file(
          'mio',
          'templates/周报模板.md',
          `# 每周进度简报

## 本周完成

- [ ] 项 1
- [ ] 项 2

## 阻塞与待确认

- 暂无

## 下周计划

- 按验收顺序推进下一张功能卡`,
          '昨天',
        ),
      ]),
    ],
  },
  blocks: {
    ownerId: 'blocks',
    label: 'RoamBlocks',
    rootPath: 'E:/demo/roamblocks',
    nodes: [
      dir('blocks', 'ui', [
        dir('blocks', 'ui/lab', [
          file(
            'blocks',
            'ui/lab/layout.ts',
            `export const MIN_CENTER = 320
export const LEFT_DEFAULT = 256
export const LEFT_RAIL = 60
export const RIGHT_DEFAULT = 520
export const RIGHT_MIN = 320

export function clamp(value: number, min: number, max: number) {
  return Math.min(max, Math.max(min, value))
}

export function layout(viewport: number, preferred: { left?: number; right?: number }) {
  const gap = viewport < 590 ? 4 : 8
  const defaultRight = clamp(Math.round(viewport * 0.38), 420, 620)
  const maxRight = Math.max(RIGHT_MIN, viewport - gap * 3 - MIN_CENTER)
  return {
    gap,
    left: clamp(preferred.left ?? LEFT_DEFAULT, 200, 320),
    right: clamp(preferred.right ?? defaultRight, RIGHT_MIN, maxRight),
    maxRight,
  }
}`,
            '刚刚',
            'M',
          ),
          file(
            'blocks',
            'ui/lab/Workspace.tsx',
            `// 双栏阻尼弹簧布局（无 CSS grid-template-columns 过渡）
// 左栏支持橡皮筋阻力 + 60px 图标轨磁吸
// 右栏支持从右侧边缘平滑滑入/滑出，不挤压正文
export const SPRING_CONFIG = {
  left: { stiffness: 320, damping: 24 },
  rightOpen: { stiffness: 320, damping: 27 },
  rightClose: { stiffness: 340, damping: 31 },
}`,
            '18 分钟前',
          ),
          file(
            'blocks',
            'ui/lab/FilesCard.tsx',
            `// 首期右侧功能卡：Bot 独立文件工作区
// 支持目录树、筛选、新建、预览/编辑、引用到输入框、撤销删除
export const CARD_ID = 'files'`,
            '刚刚',
            'A',
          ),
        ]),
        dir('blocks', 'ui/styles', [
          file(
            'blocks',
            'ui/styles/tokens.css',
            `:root {
  --tone-bg: #f6f6f7;
  --tone-bg-surface: #ffffff;
  --tone-ink: #171719;
}

.dark {
  --tone-bg: #0a0a0b;
  --tone-bg-surface: #171719;
  --tone-ink: #f2f2f3;
}`,
            '昨天',
          ),
        ]),
      ]),
      dir('blocks', 'docs', [
        file(
          'blocks',
          'docs/卡片协议.md',
          `# 卡片协议（CardDefinition）

每个挂载在右侧槽位的功能模块只需声明一份协议：

\`\`\`ts
export type CardDefinition = {
  id: string
  title: string
  icon: CardIconName
  flush?: boolean
  render: (ctx: CardSlotContext) => ReactNode
}
\`\`\`

- 默认收起，按需裂出
- 切换 Bot 时上下文自动跟随当前联系人
- 窗口宽度不足时左栏自动临时避让`,
          '8 分钟前',
        ),
      ]),
      file(
        'blocks',
        'README.md',
        `# RoamBlocks · Linear Inset 预览

- 独立纯前端组件沙盒，使用虚构演示数据
- 首期右卡已接入 **文件** 功能
- 每个 Bot 与 Mio 均拥有独立的文件夹视图与草稿状态`,
        '昨天',
      ),
    ],
  },
  views: {
    ownerId: 'views',
    label: '三视库',
    rootPath: 'E:/demo/three-views',
    nodes: [
      dir('views', 'presets', [
        file(
          'views',
          'presets/front-side-back.json',
          `{
  "name": "三视图标准导出",
  "canvas": { "width": 2400, "height": 1200, "padding": 48 },
  "panels": ["front", "side", "back"],
  "gap": 32,
  "background": "#f5f5f4"
}`,
          '4 分钟前',
          'M',
        ),
        file(
          'views',
          'presets/watermark.json',
          `{
  "enabled": false,
  "opacity": 0.18,
  "position": "bottom-right",
  "margin": 24
}`,
          '昨天',
        ),
      ]),
      dir('views', 'scripts', [
        file(
          'views',
          'scripts/export-sheet.ts',
          `export type SheetOptions = {
  padding: number
  gap: number
  format: 'png' | 'webp'
}

export function computePanelWidth(totalWidth: number, opts: SheetOptions) {
  return Math.floor((totalWidth - opts.padding * 2 - opts.gap * 2) / 3)
}`,
          '20 分钟前',
        ),
      ]),
      dir('views', 'notes', [
        file(
          'views',
          'notes/导出验收清单.md',
          `# 导出验收清单

- 正/侧/背三视图基线水平对齐
- 留白统一 48px，面板间距 32px
- 暗底与浅底角色边缘无白边`,
          '6 分钟前',
        ),
      ]),
    ],
  },
  rrin: {
    ownerId: 'rrin',
    label: 'Rrin',
    rootPath: 'E:/demo/rrin',
    nodes: [
      dir('rrin', 'prompts', [
        file(
          'rrin',
          'prompts/persona.md',
          `# Rrin 角色设定

- 语气简洁克制，先给结论再补依据
- 涉及文件改动前先列清路径与影响范围`,
          '昨天',
        ),
      ]),
      dir('rrin', 'drafts', [
        file(
          'rrin',
          'drafts/ideas.md',
          `# 灵感草稿

- 可以把常用提示词片段固定成可复用模板
- 下周再整理一版独立目录规范`,
          '2 天前',
        ),
      ]),
      file(
        'rrin',
        'config.toml',
        `[workspace]
name = "rrin"
auto_save = true

[preview]
tab_size = 2
line_numbers = true`,
        '昨天',
      ),
    ],
  },
  mix: {
    ownerId: 'mix',
    label: 'Mix',
    rootPath: 'E:/demo/mix-audio',
    nodes: [
      dir('mix', 'src', [
        dir('mix', 'src/dsp', [
          file(
            'mix',
            'src/dsp/fade.ts',
            `/**
 * 淡入首帧零交叉检测，避免切入瞬间产生爆音。
 */
export function applyFadeIn(samples: Float32Array, fadeFrames = 256): Float32Array {
  const out = new Float32Array(samples)
  const limit = Math.min(fadeFrames, out.length)
  for (let i = 0; i < limit; i++) {
    const t = i / Math.max(1, limit)
    // 等功率曲线，过渡更自然
    out[i] *= Math.sin((t * Math.PI) / 2)
  }
  return out
}`,
            '6 分钟前',
            'M',
          ),
          file(
            'mix',
            'src/dsp/buffer.ts',
            `export class RingBuffer {
  private readonly data: Float32Array
  private writeIndex = 0

  constructor(size: number) {
    this.data = new Float32Array(size)
  }

  push(sample: number) {
    this.data[this.writeIndex] = sample
    this.writeIndex = (this.writeIndex + 1) % this.data.length
  }

  get capacity() {
    return this.data.length
  }
}`,
            '18 分钟前',
            'M',
          ),
        ]),
        dir('mix', 'src/presets', [
          file(
            'mix',
            'src/presets/vocal-first.json',
            `{
  "id": "vocal-first",
  "label": "人声优先",
  "eq": { "low": -1.5, "mid": 2.4, "high": 1.2 },
  "compressor": { "threshold": -18, "ratio": 3.0 }
}`,
            '6 分钟前',
          ),
          file(
            'mix',
            'src/presets/balanced.json',
            `{
  "id": "balanced",
  "label": "均衡",
  "eq": { "low": 0, "mid": 0.5, "high": 0.4 },
  "compressor": { "threshold": -16, "ratio": 2.2 }
}`,
            '昨天',
          ),
          file(
            'mix',
            'src/presets/bass-boost.json',
            `{
  "id": "bass-boost",
  "label": "低频增强",
  "eq": { "low": 3.2, "mid": -0.4, "high": 0.6 },
  "compressor": { "threshold": -14, "ratio": 2.6 }
}`,
            '昨天',
          ),
        ]),
      ]),
      file(
        'mix',
        'README.md',
        `# Mix 音频工作区

- \`src/dsp/\`：核心淡入/淡出与环形缓冲链路
- \`src/presets/\`：3 档默认混音预设（待确认）`,
        '25 分钟前',
      ),
    ],
  },
}

function sortNodes(nodes: FsNode[]): FsNode[] {
  return [...nodes].sort((a, b) => {
    if (a.kind !== b.kind) return a.kind === 'dir' ? -1 : 1
    return a.name.localeCompare(b.name, 'zh-CN')
  })
}

export function findNodeByPath(nodes: FsNode[], targetPath: string): FsNode | null {
  for (const node of nodes) {
    if (node.path === targetPath) return node
    if (node.children) {
      const hit = findNodeByPath(node.children, targetPath)
      if (hit) return hit
    }
  }
  return null
}

export function findFirstFile(nodes: FsNode[]): FsNode | null {
  for (const node of nodes) {
    if (node.kind === 'file') return node
    if (node.children) {
      const hit = findFirstFile(node.children)
      if (hit) return hit
    }
  }
  return null
}

export function collectDirPaths(nodes: FsNode[]): string[] {
  const out: string[] = []
  for (const node of nodes) {
    if (node.kind === 'dir') {
      out.push(node.path)
      if (node.children) out.push(...collectDirPaths(node.children))
    }
  }
  return out
}

export function countFiles(nodes: FsNode[]): number {
  let count = 0
  for (const node of nodes) {
    if (node.kind === 'file') count += 1
    else if (node.children) count += countFiles(node.children)
  }
  return count
}

export function countMarkedFiles(nodes: FsNode[]): number {
  let count = 0
  for (const node of nodes) {
    if (node.kind === 'file' && (node.mark === 'M' || node.mark === 'A')) count += 1
    else if (node.children) count += countMarkedFiles(node.children)
  }
  return count
}

export function filterTree(nodes: FsNode[], query: string): FsNode[] {
  const q = query.trim().toLowerCase()
  if (!q) return nodes
  const out: FsNode[] = []
  for (const node of nodes) {
    if (node.kind === 'dir') {
      const matchedChildren = filterTree(node.children ?? [], q)
      if (matchedChildren.length > 0 || node.name.toLowerCase().includes(q)) {
        out.push({ ...node, children: matchedChildren })
      }
    } else if (node.name.toLowerCase().includes(q) || node.path.toLowerCase().includes(q)) {
      out.push(node)
    }
  }
  return out
}

export function insertNode(nodes: FsNode[], parentDirPath: string | null, newNode: FsNode): FsNode[] {
  if (parentDirPath === null) {
    return sortNodes([...nodes, newNode])
  }
  return nodes.map(node => {
    if (node.kind === 'dir' && node.path === parentDirPath) {
      return {
        ...node,
        updatedAt: '刚刚',
        children: sortNodes([...(node.children ?? []), newNode]),
      }
    }
    if (node.kind === 'dir' && node.children) {
      return { ...node, children: insertNode(node.children, parentDirPath, newNode) }
    }
    return node
  })
}

export function updateFileContent(nodes: FsNode[], targetPath: string, content: string): FsNode[] {
  return nodes.map(node => {
    if (node.kind === 'file' && node.path === targetPath) {
      return {
        ...node,
        content,
        size: formatBytes(content),
        updatedAt: '刚刚',
        mark: node.mark === 'A' ? 'A' : 'M',
      }
    }
    if (node.kind === 'dir' && node.children) {
      return { ...node, children: updateFileContent(node.children, targetPath, content) }
    }
    return node
  })
}

export function removeNodeByPath(
  nodes: FsNode[],
  targetPath: string,
  parentPath: string | null = null,
): { next: FsNode[]; removed: FsNode | null; parentPath: string | null } {
  let removed: FsNode | null = null
  let hitParent: string | null = null
  const next: FsNode[] = []

  for (const node of nodes) {
    if (node.path === targetPath) {
      removed = node
      hitParent = parentPath
      continue
    }
    if (node.kind === 'dir' && node.children) {
      const res = removeNodeByPath(node.children, targetPath, node.path)
      if (res.removed) {
        removed = res.removed
        hitParent = res.parentPath
        next.push({ ...node, children: res.next })
        continue
      }
    }
    next.push(node)
  }

  return { next, removed, parentPath: hitParent }
}
