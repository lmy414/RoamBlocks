import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import icons from '../../../apps/desktop/assets/kubai-line-icons.json'
import {
  countFiles,
  filterTree,
  findNodeByPath,
  type BotFileWorkspace,
  type FsNode,
} from './fileData'
import s from './FilesCard.module.css'

type IconName = keyof typeof icons

function Icon({ name, className }: { name: IconName; className?: string }) {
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

function isMarkdown(path: string) {
  return path.toLowerCase().endsWith('.md')
}

function isCodeFile(name: string) {
  return /\.(ts|tsx|js|jsx|mjs|json|css|toml|yml|yaml|go|rs|py|sh)$/i.test(name)
}

function renderMarkdown(source: string): ReactNode[] {
  const lines = source.split('\n')
  const blocks: ReactNode[] = []
  let i = 0
  let key = 0

  while (i < lines.length) {
    const line = lines[i]
    if (line.trim().startsWith('```')) {
      const codeLines: string[] = []
      i += 1
      while (i < lines.length && !lines[i].trim().startsWith('```')) {
        codeLines.push(lines[i])
        i += 1
      }
      i += 1
      blocks.push(
        <pre key={`k-${key++}`} className={s.mdCode}>
          <code>{codeLines.join('\n')}</code>
        </pre>,
      )
      continue
    }
    if (line.startsWith('### ')) {
      blocks.push(<h3 key={`k-${key++}`} className={s.mdH3}>{line.slice(4)}</h3>)
      i += 1
      continue
    }
    if (line.startsWith('## ')) {
      blocks.push(<h2 key={`k-${key++}`} className={s.mdH2}>{line.slice(3)}</h2>)
      i += 1
      continue
    }
    if (line.startsWith('# ')) {
      blocks.push(<h1 key={`k-${key++}`} className={s.mdH1}>{line.slice(2)}</h1>)
      i += 1
      continue
    }
    if (line.startsWith('- ')) {
      const items: string[] = []
      while (i < lines.length && lines[i].startsWith('- ')) {
        items.push(lines[i].slice(2))
        i += 1
      }
      blocks.push(
        <ul key={`k-${key++}`} className={s.mdList}>
          {items.map((item, idx) => (
            <li key={idx}>{item}</li>
          ))}
        </ul>,
      )
      continue
    }
    if (line.trim() === '') {
      i += 1
      continue
    }
    blocks.push(<p key={`k-${key++}`} className={s.mdP}>{line}</p>)
    i += 1
  }

  return blocks
}

export type FilesCardProps = {
  workspace: BotFileWorkspace
  activeBranch?: string | null
  selectedPath: string | null
  expandedDirs: string[]
  onSelectPath: (path: string | null) => void
  onToggleDir: (dirPath: string) => void
  onCreateNode: (parentDirPath: string | null, kind: 'file' | 'dir', name: string) => void
  onSaveFile: (path: string, content: string) => void
  onDeleteNode: (path: string) => void
  onUndoDelete?: () => void
  undoLabel?: string | null
  onBindRoot: (rootPath: string) => void
  onInsertReference: (path: string) => void
}

export function FilesCard({
  workspace,
  activeBranch,
  selectedPath,
  expandedDirs,
  onSelectPath,
  onToggleDir,
  onCreateNode,
  onSaveFile,
  onDeleteNode,
  onUndoDelete,
  undoLabel,
  onBindRoot,
  onInsertReference,
}: FilesCardProps) {
  const [filter, setFilter] = useState('')
  const [mobileView, setMobileView] = useState<'tree' | 'preview'>('tree')
  const [creating, setCreating] = useState<{ kind: 'file' | 'dir'; parent: string | null } | null>(null)
  const [createName, setCreateName] = useState('')
  const [createError, setCreateError] = useState<string | null>(null)
  const [editing, setEditing] = useState(false)
  const [draftContent, setDraftContent] = useState('')
  const [mdMode, setMdMode] = useState<'preview' | 'source'>('preview')
  const [copied, setCopied] = useState(false)
  const [referenced, setReferenced] = useState(false)
  const [bindPath, setBindPath] = useState('')

  const createInputRef = useRef<HTMLInputElement>(null)
  const editorRef = useRef<HTMLTextAreaElement>(null)

  const selectedNode = useMemo(
    () => (selectedPath ? findNodeByPath(workspace.nodes, selectedPath) : null),
    [workspace.nodes, selectedPath],
  )
  const selectedFile = selectedNode?.kind === 'file' ? selectedNode : null

  const filteredNodes = useMemo(
    () => filterTree(workspace.nodes, filter),
    [workspace.nodes, filter],
  )
  const totalFiles = useMemo(() => countFiles(workspace.nodes), [workspace.nodes])

  const expandedSet = useMemo(() => new Set(expandedDirs), [expandedDirs])

  // Reset transient local UI state when switching Bot workspace
  useEffect(() => {
    setFilter('')
    setCreating(null)
    setCreateName('')
    setCreateError(null)
    setEditing(false)
    setBindPath('')
    setMobileView('tree')
  }, [workspace.ownerId])

  // Exit editing cleanly if selected file changes
  useEffect(() => {
    setEditing(false)
    setDraftContent(selectedFile?.content ?? '')
    setCopied(false)
    setReferenced(false)
  }, [selectedFile?.path])

  useEffect(() => {
    if (!creating) return
    const id = requestAnimationFrame(() => createInputRef.current?.focus())
    return () => cancelAnimationFrame(id)
  }, [creating])

  useEffect(() => {
    if (editing) editorRef.current?.focus()
  }, [editing])

  if (workspace.rootPath === null) {
    const cleanDefault = `E:/demo/${workspace.ownerId}`
    return (
      <div className={s.root}>
        <div className={s.emptyWorkspace}>
          <div className={s.emptyIcon}>
            <Icon name="folder" />
          </div>
          <h3 className={s.emptyTitle}>{workspace.label} 暂未关联文件夹</h3>
          <p className={s.emptyDesc}>
            每个 Bot 都有自己独立的文件区。先关联一个目录，后续的文件浏览、编辑与引用都会隔离在该目录内。
          </p>
          <form
            className={s.bindForm}
            onSubmit={event => {
              event.preventDefault()
              const next = (bindPath.trim() || cleanDefault).replace(/\\+/g, '/')
              onBindRoot(next)
            }}
          >
            <input
              type="text"
              className={s.bindInput}
              aria-label="文件夹路径"
              placeholder={`例如 ${cleanDefault}`}
              value={bindPath}
              onChange={event => setBindPath(event.target.value)}
            />
            <button type="submit" className={s.bindBtn}>
              关联文件夹
            </button>
          </form>
        </div>
      </div>
    )
  }

  const rootFolderName = workspace.rootPath.split('/').filter(Boolean).pop() ?? workspace.rootPath

  function resolveCreateParent(): string | null {
    if (!selectedNode) return null
    if (selectedNode.kind === 'dir') return selectedNode.path
    const parts = selectedNode.path.split('/')
    parts.pop()
    return parts.length > 0 ? parts.join('/') : null
  }

  function startCreate(kind: 'file' | 'dir') {
    const parent = resolveCreateParent()
    setCreating({ kind, parent })
    setCreateName('')
    setCreateError(null)
    if (parent && !expandedSet.has(parent)) onToggleDir(parent)
  }

  function submitCreate() {
    if (!creating) return
    const trimmed = createName.trim()
    if (!trimmed) {
      setCreateError('请输入名称')
      return
    }
    if (trimmed.includes('/') || trimmed.includes('\\')) {
      setCreateError('名称不能包含路径分隔符')
      return
    }
    const candidatePath = creating.parent ? `${creating.parent}/${trimmed}` : trimmed
    if (findNodeByPath(workspace.nodes, candidatePath)) {
      setCreateError('同名项已存在')
      return
    }
    onCreateNode(creating.parent, creating.kind, trimmed)
    if (creating.kind === 'file') {
      setMobileView('preview')
    }
    setCreating(null)
    setCreateName('')
    setCreateError(null)
  }

  function handleSave() {
    if (!selectedFile) return
    onSaveFile(selectedFile.path, draftContent)
    setEditing(false)
  }

  async function handleCopyPath() {
    if (!selectedFile || !workspace.rootPath) return
    const full = `${workspace.rootPath}/${selectedFile.path}`
    try {
      await navigator.clipboard?.writeText(full)
    } catch {
      // Clipboard may be unavailable in headless contexts.
    }
    setCopied(true)
    window.setTimeout(() => setCopied(false), 1400)
  }

  function handleReference() {
    if (!selectedFile) return
    onInsertReference(selectedFile.path)
    setReferenced(true)
    window.setTimeout(() => setReferenced(false), 1400)
  }

  const isDirty = editing && draftContent !== (selectedFile?.content ?? '')
  const crumbParts = selectedFile ? selectedFile.path.split('/') : []
  const crumbFile = crumbParts.pop() ?? ''
  const crumbDir = crumbParts.join(' / ')
  const showMarkdownPreview = Boolean(selectedFile && isMarkdown(selectedFile.path) && mdMode === 'preview' && !editing)

  function renderNodes(nodes: FsNode[], depth: number): ReactNode {
    return nodes.map(node => {
      const isDir = node.kind === 'dir'
      const isExpanded = isDir && (filter.trim().length > 0 || expandedSet.has(node.path))
      const isSelected = selectedPath === node.path
      const padStart = 8 + depth * 14

      return (
        <div key={node.id} role="treeitem" aria-expanded={isDir ? isExpanded : undefined} aria-selected={isSelected}>
          <div
            className={s.row}
            data-path={node.path}
            data-kind={node.kind}
            aria-selected={isSelected}
            tabIndex={0}
            style={{ paddingInlineStart: `${padStart}px` }}
            onClick={() => {
              if (isDir) {
                onSelectPath(node.path)
                onToggleDir(node.path)
              } else {
                onSelectPath(node.path)
                setMobileView('preview')
              }
            }}
            onKeyDown={event => {
              if (event.key === 'Enter' || event.key === ' ') {
                event.preventDefault()
                if (isDir) {
                  onSelectPath(node.path)
                  onToggleDir(node.path)
                } else {
                  onSelectPath(node.path)
                  setMobileView('preview')
                }
              }
            }}
          >
            <span className={`${s.chevronSlot} ${isExpanded ? s.chevronExpanded : ''}`}>
              {isDir && <Icon name="chevron-right" />}
            </span>
            <Icon
              name={isDir ? 'folder' : isCodeFile(node.name) ? 'file-code' : 'file-text'}
              className={s.nodeIcon}
            />
            <span className={s.nodeName} title={node.path}>
              {node.name}
            </span>
            {!isDir && node.size && (
              <span className={`tone-tabular ${s.rowMeta}`}>
                <span>{node.size}</span>
              </span>
            )}
            {node.mark && (
              <span className={`tone-tabular ${s.gitMark}`} data-mark={node.mark}>
                {node.mark}
              </span>
            )}
            <button
              type="button"
              className={`tone-focus ${s.rowDeleteBtn}`}
              title={`删除 ${node.name}`}
              aria-label={`删除 ${node.name}`}
              onClick={event => {
                event.stopPropagation()
                onDeleteNode(node.path)
              }}
            >
              <Icon name="x" />
            </button>
          </div>
          {isDir && node.children && node.children.length > 0 && (
            <div className={s.dirGroup} role="group" data-open={isExpanded ? 'true' : 'false'}>
              <div className={s.dirGroupInner} inert={!isExpanded}>
                {renderNodes(node.children, depth + 1)}
              </div>
            </div>
          )}
        </div>
      )
    })
  }

  const effectiveMobileView = selectedFile ? mobileView : 'tree'

  return (
    <div className={s.root} data-mobile-view={effectiveMobileView} data-owner={workspace.ownerId}>
      <div className={s.stage}>
        <div className={s.track}>
      <aside className={s.treePane} aria-label="文件夹目录">
        <div className={s.treeHead}>
          <span className={s.rootName} title={workspace.rootPath}>
            {rootFolderName}
          </span>
          <span className={`tone-tabular ${s.countBadge}`}>{totalFiles}</span>
          <div className={s.treeActions}>
            <button
              type="button"
              className={`tone-focus ${s.iconBtn}`}
              title="新建文件"
              aria-label="新建文件"
              onClick={() => startCreate('file')}
            >
              <Icon name="plus" />
            </button>
            <button
              type="button"
              className={`tone-focus ${s.iconBtn}`}
              title="新建文件夹"
              aria-label="新建文件夹"
              onClick={() => startCreate('dir')}
            >
              <Icon name="folder" />
            </button>
          </div>
        </div>

        <div className={s.filterBar}>
          <Icon name="search" className={s.filterIcon} />
          <input
            type="text"
            className={s.filterInput}
            aria-label="筛选文件"
            placeholder="筛选文件…"
            value={filter}
            onChange={event => setFilter(event.target.value)}
            onKeyDown={event => {
              if (event.key === 'Escape' && filter) {
                event.stopPropagation()
                setFilter('')
              }
            }}
          />
          {filter && (
            <button
              type="button"
              className={`tone-focus ${s.iconBtn}`}
              aria-label="清空筛选"
              onClick={() => setFilter('')}
            >
              <Icon name="x" />
            </button>
          )}
        </div>

        <div className={s.createWrap} data-open={creating ? 'true' : 'false'}>
          <div className={s.createWrapInner} inert={!creating}>
            <div className={s.createRow}>
              <div className={s.createLabel}>
                {creating?.parent ? `在 ${creating.parent}/ 下` : '在根目录'}新建
                {creating?.kind === 'dir' ? '文件夹' : '文件'}
              </div>
              <div className={s.createInputWrap}>
                <input
                  ref={createInputRef}
                  type="text"
                  className={s.createInput}
                  aria-label={creating?.kind === 'dir' ? '新文件夹名称' : '新文件名称'}
                  placeholder={creating?.kind === 'dir' ? 'folder-name' : 'notes.ts'}
                  value={createName}
                  onChange={event => {
                    setCreateName(event.target.value)
                    if (createError) setCreateError(null)
                  }}
                  onKeyDown={event => {
                    if (event.key === 'Enter') {
                      event.preventDefault()
                      submitCreate()
                    } else if (event.key === 'Escape') {
                      event.stopPropagation()
                      setCreating(null)
                      setCreateName('')
                      setCreateError(null)
                    }
                  }}
                />
                <button
                  type="button"
                  className={`tone-focus ${s.iconBtn}`}
                  aria-label="确认新建"
                  onClick={submitCreate}
                >
                  <Icon name="check" />
                </button>
                <button
                  type="button"
                  className={`tone-focus ${s.iconBtn}`}
                  aria-label="取消新建"
                  onClick={() => {
                    setCreating(null)
                    setCreateName('')
                    setCreateError(null)
                  }}
                >
                  <Icon name="x" />
                </button>
              </div>
              {createError && <div className={s.createError}>{createError}</div>}
            </div>
          </div>
        </div>

        <div className={`linear-scroll ${s.treeScroll}`} role="tree" aria-label="文件目录">
          <div key={workspace.ownerId} className={s.treeAnim}>
            {filteredNodes.length > 0 ? (
              renderNodes(filteredNodes, 0)
            ) : (
              <div className={s.treeEmpty}>
                {filter.trim() ? '没有匹配的文件' : '文件夹为空，点右上角 + 新建'}
              </div>
            )}
          </div>
        </div>
      </aside>

      <div className={s.previewPane} aria-label="文件预览与编辑">
        {selectedFile ? (
          <>
            <div className={s.previewHead}>
              <button
                type="button"
                className={`tone-focus ${s.actionBtn} ${s.backBtn}`}
                aria-label="返回目录"
                onClick={() => setMobileView('tree')}
              >
                <Icon name="arrow-left" />
                <span>目录</span>
              </button>
              <div className={s.crumb} title={selectedFile.path}>
                {crumbDir && <span className={s.crumbDir}>{crumbDir} /</span>}
                <span className={s.crumbFile}>{crumbFile}</span>
                {isDirty && <span className={s.dirtyDot} title="未保存" aria-label="未保存" />}
                {activeBranch && <span className={s.branchTag}>{activeBranch}</span>}
              </div>
              <div className={s.previewActions}>
                {!editing && (
                  <>
                    <button
                      type="button"
                      className={`tone-focus ${s.actionBtn}`}
                      title="插入引用到输入框"
                      onClick={handleReference}
                    >
                      <Icon name="paperclip" />
                      <span>{referenced ? '已插入' : '引用'}</span>
                    </button>
                    <button
                      type="button"
                      className={`tone-focus ${s.iconBtn}`}
                      title={copied ? '已复制路径' : '复制路径'}
                      aria-label={copied ? '已复制路径' : '复制路径'}
                      onClick={handleCopyPath}
                    >
                      <Icon name={copied ? 'check' : 'copy'} />
                    </button>
                    {isMarkdown(selectedFile.path) && (
                      <button
                        type="button"
                        className={`tone-focus ${s.actionBtn}`}
                        onClick={() => setMdMode(prev => (prev === 'preview' ? 'source' : 'preview'))}
                      >
                        {mdMode === 'preview' ? '源码' : '预览'}
                      </button>
                    )}
                    <button
                      type="button"
                      className={`tone-focus ${s.actionBtn}`}
                      onClick={() => {
                        setDraftContent(selectedFile.content ?? '')
                        setEditing(true)
                      }}
                    >
                      编辑
                    </button>
                  </>
                )}
                {editing && (
                  <>
                    <button
                      type="button"
                      className={`tone-focus ${s.actionBtn}`}
                      onClick={() => {
                        setDraftContent(selectedFile.content ?? '')
                        setEditing(false)
                      }}
                    >
                      取消
                    </button>
                    <button
                      type="button"
                      className={`tone-focus ${s.actionBtn} ${s.actionPrimary}`}
                      onClick={handleSave}
                    >
                      保存
                    </button>
                  </>
                )}
              </div>
            </div>

            <div className={`linear-scroll ${s.previewBody}`}>
              <div
                key={`${workspace.ownerId}:${selectedFile.path}:${editing ? 'edit' : showMarkdownPreview ? 'md' : 'code'}`}
                className={s.contentAnim}
              >
                {editing ? (
                  <textarea
                    ref={editorRef}
                    className={s.editor}
                    aria-label="文件内容编辑器"
                    spellCheck={false}
                    value={draftContent}
                    onChange={event => setDraftContent(event.target.value)}
                    onKeyDown={event => {
                      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 's') {
                        event.preventDefault()
                        handleSave()
                      } else if (event.key === 'Escape') {
                        event.stopPropagation()
                        setDraftContent(selectedFile.content ?? '')
                        setEditing(false)
                      }
                    }}
                  />
                ) : showMarkdownPreview ? (
                  <article className={s.markdown}>
                    {renderMarkdown(selectedFile.content ?? '')}
                  </article>
                ) : (
                  <div className={s.codeTable} role="region" aria-label="文件内容">
                    {(selectedFile.content ?? '').split('\n').map((line, index) => (
                      <div key={index} className={s.codeLine}>
                        <span className={`tone-tabular ${s.lineNo}`}>{index + 1}</span>
                        <span className={s.lineText}>{line || ' '}</span>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            </div>
          </>
        ) : (
          <div className={s.emptySelection}>
            <Icon name="file-text" />
            <span>从左侧选择文件查看或编辑</span>
          </div>
        )}
      </div>
        </div>
      </div>

      {undoLabel && onUndoDelete && (
        <div className={s.undoBar} role="status" aria-live="polite">
          <span>已删除 {undoLabel}</span>
          <button type="button" className={`tone-focus ${s.undoBtn}`} onClick={onUndoDelete}>
            撤销
          </button>
        </div>
      )}
    </div>
  )
}
