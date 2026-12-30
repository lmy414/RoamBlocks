import { Button } from "@earendil-works/elanor-react";
import type { SessionId } from "@earendil-works/pi-roam/v1";
import { useEffect, useRef, useState } from "react";
import type { Command, Dashboard, Memory, Space } from "./contract.ts";
import styles from "./notebook.module.css";

type Props = {
	session: SessionId;
	data: Dashboard;
	layout: "A" | "B" | "C";
	busy: boolean;
	run: (command: Command) => Promise<void>;
};

type Capture = NonNullable<Dashboard["capture"]>;
type Candidate = Capture["candidates"][number];

type Action =
	| { kind: "capture"; enabled: boolean }
	| { kind: "discardCandidate"; candidate: Candidate }
	| { kind: "acceptCandidate"; candidate: Candidate }
	| { kind: "remember" }
	| { kind: "edit"; original: Memory }
	| { kind: "forget"; original: Memory }
	| { kind: "merge"; originals: Memory[] };

type EditAction = Exclude<Action, { kind: "forget" | "capture" | "discardCandidate" }>;
type MemoryCommand = Extract<Command, { kind: Action["kind"] }>;

type Content = Pick<Memory, "title" | "text" | "tags" | "pinned">;

function initial(action: EditAction): Content {
	if (action.kind === "edit") return action.original;
	if (action.kind === "acceptCandidate") return { ...action.candidate, tags: [], pinned: false };
	if (action.kind === "remember") return { title: "", text: "", tags: [], pinned: false };
	const { originals } = action;
	return {
		title: originals[0].title,
		text: originals.map(({ title, text }) => `${title}\n${text}`).join("\n\n"),
		tags: [...new Set(originals.flatMap((m) => m.tags))],
		pinned: originals.some((m) => m.pinned),
	};
}

function scopeName(spaces: Space[], id: string) {
	if (!id) return "个人";
	const space = spaces.find((s) => s.id === id);
	if (!space) return `事项 ${id}`;
	const duplicate = spaces.some((s) => s.id !== id && s.name === space.name);
	return `事项 · ${space.name}${duplicate ? `（${id}）` : ""}`;
}

function matches(memory: Memory, query: string) {
	const term = query.trim().normalize("NFKC").toLowerCase();
	return [memory.title, memory.text, ...memory.tags].some((value) =>
		value.normalize("NFKC").toLowerCase().includes(term),
	);
}

function sourceName(source: string) {
	switch (source) {
		case "owner":
			return "站长手动记录";
		case "explicit":
			return "明确记录";
		case "merge":
			return "记忆归并";
		case "capture":
			return "对话候选确认";
		default:
			return source;
	}
}

function ScopeSelector({
	spaces,
	scope,
	disabled,
	choose,
}: {
	spaces: Space[];
	scope: string;
	disabled: boolean;
	choose: (id: string) => void;
}) {
	return (
		<label>
			范围
			<select className={styles.field} value={scope} disabled={disabled} onChange={(e) => choose(e.target.value)}>
				<option value="">个人</option>
				{spaces.map((s) => (
					<option key={s.id} value={s.id}>
						{scopeName(spaces, s.id)}
					</option>
				))}
			</select>
		</label>
	);
}

function Entry({ memory, header = true }: { memory: Memory; header?: boolean }) {
	return (
		<article className={styles.stack}>
			{header && (
				<strong>
					{memory.pinned && "置顶 · "}
					{memory.title}
				</strong>
			)}
			<span className={styles.note}>
				来源 {sourceName(memory.source)} · 版本 {memory.revision}
			</span>
			{memory.tags.length > 0 && (
				<div className={styles.row}>
					{memory.tags.map((tag) => (
						<span key={tag}>#{tag}</span>
					))}
				</div>
			)}
			<div className={styles.body}>{memory.text}</div>
		</article>
	);
}

type EditorProps = {
	action: EditAction;
	scope: string;
	memories: Memory[];
	spaces: Space[];
	busy: boolean;
	cancel: () => void;
	submit: (command: MemoryCommand) => void;
};

function Editor({ action, scope, memories, spaces, busy, cancel, submit }: EditorProps) {
	const [draft, setDraft] = useState(() => initial(action));
	const [destination, setDestination] = useState("");
	const [tag, setTag] = useState("");
	const [preview, setPreview] = useState(false);
	const [discard, setDiscard] = useState(false);
	const editor = useRef<HTMLDivElement>(null);
	useEffect(() => {
		if (preview || discard) editor.current?.focus();
	}, [preview, discard]);
	const [base, setBase] = useState(action.kind === "edit" ? action.original : undefined);
	const request = useRef<{ payload: string; id: string } | undefined>(undefined);
	const tags = [...new Set([...draft.tags, tag.trim()].filter(Boolean))];
	const { title, text, pinned } = draft;
	const content = { title, text, tags };
	const latest = base && memories.find((m) => m.id === base.id);
	const changed = base && latest?.revision !== base.revision;
	const staleMerge =
		action.kind === "merge" &&
		action.originals.some(
			(original) => !memories.some((m) => m.id === original.id && m.revision === original.revision),
		);
	const missingSpace = action.kind === "acceptCandidate" && !!destination && !spaces.some((s) => s.id === destination);
	const invalid = missingSpace || !title.trim() || !text.trim() || text.length > 16000 || tags.length > 32;

	function save() {
		if (invalid || changed || staleMerge || busy) return;
		if (action.kind === "acceptCandidate") {
			submit({
				kind: "acceptCandidate",
				id: action.candidate.id,
				title,
				text,
				...(destination && { space: destination }),
			});
			return;
		}
		if (base) {
			submit({ kind: "edit", id: base.id, revision: base.revision, ...content, pinned });
			return;
		}
		if (action.kind === "merge" && !preview) {
			setPreview(true);
			return;
		}
		// A retry after a lost response must reuse the same request for the same content.
		const payload = JSON.stringify({ ...content, pinned });
		if (request.current?.payload !== payload) request.current = { payload, id: crypto.randomUUID() };
		const requestId = request.current.id;
		if (action.kind === "merge") {
			submit({
				kind: "merge",
				ids: action.originals.map((m) => m.id),
				revisions: action.originals.map((m) => m.revision),
				...content,
				requestId,
			});
		} else {
			submit({ kind: "remember", ...content, pinned, ...(scope && { space: scope }), requestId });
		}
	}

	return (
		<div className={styles.stack} ref={editor} tabIndex={-1}>
			<strong>
				{action.kind === "acceptCandidate"
					? "核对候选记忆"
					: action.kind === "merge"
						? "归并记忆"
						: base
							? `编辑记忆 · 版本 ${base.revision}`
							: "新增记忆"}
			</strong>
			{changed && (
				<div className={styles.stack} role="alert">
					{latest ? (
						<>
							<span>记忆版本已更新，草稿已保留。请核对最新内容，保存时将用草稿覆盖该版本。</span>
							<Entry memory={latest} />
							<Button disabled={busy} onClick={() => setBase(latest)}>
								沿用草稿，改用版本 {latest.revision}
							</Button>
						</>
					) : (
						"这条记忆已移除，草稿已保留。"
					)}
				</div>
			)}
			{staleMerge && <p role="alert">原记忆已更新或移除，草稿已保留。请复制草稿后重新选择。</p>}
			{preview && action.kind === "merge" ? (
				<>
					<p>确认归并后，以下 {action.originals.length} 条记忆及其全部历史版本将被删除，无法撤销。</p>
					{action.originals.map((m) => (
						<div key={m.id}>
							{m.title} · 版本 {m.revision}
						</div>
					))}
					<strong>归并后的记忆{pinned && " · 置顶"}</strong>
					<div>{title}</div>
					{tags.length > 0 && (
						<div className={styles.row}>
							{tags.map((t) => (
								<span key={t}>#{t}</span>
							))}
						</div>
					)}
					<div className={styles.body}>{text}</div>
				</>
			) : (
				<>
					{action.kind === "acceptCandidate" && (
						<>
							<ScopeSelector spaces={spaces} scope={destination} disabled={busy} choose={setDestination} />
							{missingSpace && <span role="alert">所选事项已移除，请重新选择范围。</span>}
						</>
					)}
					<label>
						标题（必填）
						<input
							className={styles.field}
							aria-label="标题"
							required
							maxLength={200}
							disabled={busy}
							value={title}
							onChange={(e) => setDraft({ ...draft, title: e.target.value })}
						/>
					</label>
					<label>
						正文（必填）
						<textarea
							className={styles.field}
							aria-label="正文"
							required
							rows={6}
							maxLength={16000}
							disabled={busy}
							value={text}
							onChange={(e) => setDraft({ ...draft, text: e.target.value })}
						/>
					</label>
					{text.length > 16000 && <span role="alert">正文超过 16000 字，请缩短后再归并。</span>}
					{action.kind !== "acceptCandidate" && (
						<>
							<label>
								标签
								<input
									className={styles.field}
									maxLength={64}
									onKeyDown={(e) => {
										if (e.key === "Enter" && !e.nativeEvent.isComposing && tag.trim()) {
											e.preventDefault();
											setDraft({ ...draft, tags });
											setTag("");
										}
									}}
									disabled={busy}
									value={tag}
									onChange={(e) => setTag(e.target.value)}
								/>
							</label>
							<div className={styles.row}>
								<Button
									hierarchy="tertiary"
									disabled={busy || !tag.trim()}
									onClick={() => {
										setDraft({ ...draft, tags });
										setTag("");
									}}
								>
									添加标签
								</Button>
								{draft.tags.map((t) => (
									<Button
										key={t}
										hierarchy="tertiary"
										disabled={busy}
										aria-label={`移除标签 ${t}`}
										onClick={() => setDraft({ ...draft, tags: draft.tags.filter((value) => value !== t) })}
									>
										#{t} ×
									</Button>
								))}
							</div>
							{tags.length > 32 && <span role="alert">最多保留 32 个标签。</span>}
							{action.kind === "merge" ? (
								<span>{pinned ? "归并后保留置顶" : "归并后不置顶"}</span>
							) : (
								<label>
									<input
										type="checkbox"
										checked={pinned}
										disabled={busy}
										onChange={(e) => setDraft({ ...draft, pinned: e.target.checked })}
									/>
									置顶
								</label>
							)}
						</>
					)}
					<span className={styles.note}>请勿写入密码、密钥或其他机密。</span>
				</>
			)}
			{discard ? (
				<div className={styles.row}>
					<span>放弃当前草稿？</span>
					<Button disabled={busy} onClick={cancel}>
						确认放弃
					</Button>
					<Button hierarchy="tertiary" disabled={busy} onClick={() => setDiscard(false)}>
						保留草稿
					</Button>
				</div>
			) : (
				<div className={styles.row}>
					<Button disabled={busy || invalid || changed || staleMerge} onClick={save}>
						{action.kind === "acceptCandidate"
							? "确认入库"
							: preview
								? "确认归并"
								: action.kind === "merge"
									? "预览归并"
									: "保存记忆"}
					</Button>
					{preview && (
						<Button hierarchy="tertiary" disabled={busy} onClick={() => setPreview(false)}>
							返回编辑
						</Button>
					)}
					<Button hierarchy="tertiary" disabled={busy} onClick={() => setDiscard(true)}>
						取消
					</Button>
				</div>
			)}
		</div>
	);
}

function CandidateList({ capture, busy, open }: { capture: Capture; busy: boolean; open: (action: Action) => void }) {
	if (!capture.available) return <span className={styles.note}>仅站长在独享的私人主对话中可用候选提取。</span>;
	return (
		<section className={styles.stack}>
			<div className={styles.row}>
				<span className={styles.title}>从新对话提取候选</span>
				<Button
					density="compact"
					disabled={busy}
					onClick={() => open({ kind: "capture", enabled: !capture.enabled })}
				>
					{capture.enabled ? "关闭提取" : "开启提取"}
				</Button>
			</div>
			{capture.enabled && (
				<details className={styles.candidates}>
					<summary>待确认候选（{capture.candidates.length}）</summary>
					{capture.candidates.length === 0 && <p className={styles.note}>暂无待确认候选</p>}
					{capture.candidates.map((candidate) => (
						<article className={styles.item} key={candidate.id}>
							<strong>{candidate.title}</strong>
							<span className={styles.note}>{new Date(candidate.createdAt).toLocaleString("zh-CN")}</span>
							<div className={styles.body}>{candidate.text}</div>
							<div className={styles.row}>
								<Button
									density="compact"
									disabled={busy}
									onClick={() => open({ kind: "acceptCandidate", candidate })}
								>
									编辑并确认
								</Button>
								<Button
									density="compact"
									hierarchy="tertiary"
									disabled={busy}
									onClick={() => open({ kind: "discardCandidate", candidate })}
								>
									忽略
								</Button>
							</div>
						</article>
					))}
				</details>
			)}
		</section>
	);
}

function validAction(action: Action | undefined, capture?: Capture) {
	if (action?.kind === "capture") return capture?.available && action.enabled !== capture.enabled;
	if (action?.kind === "acceptCandidate" || action?.kind === "discardCandidate") {
		return capture?.available && capture.enabled && capture.candidates.some((c) => c.id === action.candidate.id);
	}
	return true;
}

export function Notebook(props: Props) {
	return <SessionNotebook key={props.session} {...props} />;
}

function SessionNotebook({ data, layout, run, busy }: Props) {
	const [scope, setScope] = useState("");
	const [query, setQuery] = useState("");
	const [selected, setSelected] = useState<string[]>([]);
	const [active, setActive] = useState<string>();
	const [current, setAction] = useState<Action>();
	const { capture } = data;
	const action = validAction(current, capture) ? current : undefined;
	const [feedback, setFeedback] = useState<{ message: string; error?: boolean }>();
	const [pending, setPending] = useState(false);
	const focus = useRef<HTMLDivElement>(null);
	const returnFocus = useRef(false);
	const locked = busy || pending;
	const scoped = data.memories.filter((m) => (m.space ?? "") === scope);
	const visible = scoped
		.filter((m) => matches(m, query))
		.sort((a, b) => Number(b.pinned) - Number(a.pinned) || b.updatedAt - a.updatedAt);
	const chosen = visible.filter((m) => selected.includes(m.id));
	const detail = visible.find((m) => m.id === active) ?? visible[0];
	const name = scopeName(data.spaces, scope);
	const staleForget =
		action?.kind === "forget" &&
		!scoped.some((m) => m.id === action.original.id && m.revision === action.original.revision);

	useEffect(() => {
		if (!action && current) setAction(undefined);
		if (action || returnFocus.current) focus.current?.focus();
		returnFocus.current = !!action;
	}, [action, current]);

	function open(next?: Action) {
		setAction(next);
		setFeedback(undefined);
	}

	async function submit(command: MemoryCommand) {
		if (locked || !data.enabled) return;
		setPending(true);
		setFeedback(undefined);
		try {
			await run(command);
			setAction(undefined);
			setSelected([]);
			setFeedback({
				message: {
					capture: command.kind === "capture" && command.enabled ? "已开启候选提取" : "已关闭候选提取",
					acceptCandidate: "已将候选存为记忆",
					discardCandidate: "已忽略候选",
					remember: "已新增记忆",
					edit: "已保存记忆",
					forget: "已忘记这条记忆",
					merge: "已归并记忆",
				}[command.kind],
			});
		} catch (error) {
			setFeedback({
				error: true,
				message: error instanceof Error && error.message ? error.message : "记忆操作失败，请重试",
			});
		} finally {
			setPending(false);
		}
	}

	if (!data.enabled) return <p>请先在主会话启用总管。</p>;
	const actions = (memory: Memory) => (
		<div className={styles.row}>
			<Button hierarchy="tertiary" disabled={locked} onClick={() => open({ kind: "edit", original: memory })}>
				编辑
			</Button>
			<Button hierarchy="tertiary" disabled={locked} onClick={() => open({ kind: "forget", original: memory })}>
				忘记
			</Button>
		</div>
	);
	function rows(items: Memory[]) {
		return items.map((m) => (
			<div key={m.id} className={styles.item}>
				<div className={styles.row}>
					<label>
						<input
							type="checkbox"
							aria-label={`选择归并 ${m.title}`}
							disabled={locked}
							checked={selected.includes(m.id)}
							onChange={(e) =>
								setSelected(e.target.checked ? [...selected, m.id] : selected.filter((id) => id !== m.id))
							}
						/>
					</label>
					{layout === "C" ? (
						<button
							type="button"
							className={styles.choose}
							aria-pressed={detail?.id === m.id}
							onClick={() => setActive(m.id)}
						>
							{m.pinned && "置顶 · "}
							{m.title}
						</button>
					) : (
						<>
							{layout === "A" && <strong className={styles.title}>{m.title}</strong>}
							{actions(m)}
						</>
					)}
				</div>
				{layout === "A" && <Entry memory={m} header={false} />}
				{layout === "B" && (
					<details>
						<summary>
							{m.pinned && "置顶 · "}
							{m.title} · 版本 {m.revision}
						</summary>
						<Entry memory={m} header={false} />
					</details>
				)}
			</div>
		));
	}
	return (
		<div className={styles.stack} data-notebook-layout={layout} ref={focus} tabIndex={-1}>
			{!action && capture && <CandidateList capture={capture} busy={locked} open={open} />}
			{action?.kind !== "capture" && action?.kind !== "acceptCandidate" && action?.kind !== "discardCandidate" && (
				<div className={styles.row}>
					<ScopeSelector
						spaces={data.spaces}
						scope={scope}
						disabled={locked || !!action}
						choose={(id) => {
							setScope(id);
							setQuery("");
							setSelected([]);
							setActive(undefined);
							setFeedback(undefined);
						}}
					/>
					{!action && (
						<Button disabled={locked} onClick={() => open({ kind: "remember" })}>
							新增记忆
						</Button>
					)}
				</div>
			)}
			{feedback && <div role={feedback.error ? "alert" : "status"}>{feedback.message}</div>}
			{action ? (
				<div className={styles.stack}>
					{action.kind === "capture" || action.kind === "discardCandidate" ? (
						<>
							{action.kind === "capture" ? (
								<>
									<strong>{action.enabled ? "开启候选提取？" : "关闭候选提取？"}</strong>
									<p>
										{action.enabled
											? "本地规则只分析开启后你在当前独享私人主对话中亲自输入的短句，提取长期偏好或自述。每条候选都要由你确认后才会存为记忆。"
											: "关闭后将停止提取并清空所有待确认候选，已保存的记忆会保留。"}
									</p>
								</>
							) : (
								<>
									<strong>忽略这条候选？</strong>
									<span>{action.candidate.title}</span>
									<div className={styles.body}>{action.candidate.text}</div>
								</>
							)}
							<div className={styles.row}>
								<Button
									disabled={locked}
									onClick={() =>
										submit(
											action.kind === "capture"
												? action
												: { kind: "discardCandidate", id: action.candidate.id },
										)
									}
								>
									{action.kind === "capture" ? (action.enabled ? "确认开启" : "确认关闭") : "确认忽略"}
								</Button>
								<Button hierarchy="tertiary" disabled={locked} onClick={() => open()}>
									取消
								</Button>
							</div>
						</>
					) : (
						<>
							{action.kind !== "acceptCandidate" && <span className={styles.note}>{name}</span>}
							{action.kind === "forget" ? (
								<>
									<p>忘记这条记忆将删除它的全部历史版本，无法撤销。</p>
									<Entry memory={action.original} />
									{staleForget && <p role="alert">记忆已更新或移除，请返回列表核对。</p>}
									<div className={styles.row}>
										<Button
											disabled={locked || staleForget}
											onClick={() =>
												submit({
													kind: "forget",
													id: action.original.id,
													revision: action.original.revision,
												})
											}
										>
											确认忘记
										</Button>
										<Button hierarchy="tertiary" disabled={locked} onClick={() => open()}>
											取消
										</Button>
									</div>
								</>
							) : (
								<Editor
									action={action}
									scope={scope}
									spaces={data.spaces}
									memories={scoped}
									busy={locked}
									cancel={() => open()}
									submit={submit}
								/>
							)}
						</>
					)}
				</div>
			) : (
				<>
					<label>
						搜索记忆
						<input
							type="search"
							className={styles.field}
							placeholder="标题、正文或标签"
							value={query}
							onChange={(e) => {
								setQuery(e.target.value);
								setSelected([]);
							}}
						/>
					</label>
					{visible.length === 0 ? (
						<p>{query.trim() ? "没有匹配的记忆" : "此范围暂无记忆"}</p>
					) : (
						<>
							<div className={styles.row}>
								<span className={styles.note}>{visible.length} 条记忆</span>
								<Button
									hierarchy="tertiary"
									disabled={locked || chosen.length < 2}
									onClick={() => open({ kind: "merge", originals: chosen })}
								>
									归并所选（{chosen.length}）
								</Button>
							</div>
							<div className={layout === "C" ? styles.split : styles.stack}>
								<div className={layout === "B" ? styles.compact : styles.stack}>
									{layout === "A"
										? [true, false].map((pinned) => {
												const group = visible.filter((m) => m.pinned === pinned);
												return (
													group.length > 0 && (
														<section className={styles.stack} key={String(pinned)}>
															<strong>{pinned ? "置顶" : "其他记忆"}</strong>
															{rows(group)}
														</section>
													)
												);
											})
										: rows(visible)}
								</div>
								{layout === "C" && detail && (
									<div className={styles.stack}>
										<Entry memory={detail} />
										{actions(detail)}
									</div>
								)}
							</div>
						</>
					)}
				</>
			)}
		</div>
	);
}
