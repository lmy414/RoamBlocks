import { BACKGROUND_CONTEXT } from "@earendil-works/pi-roam/v1";
import { useHost } from "@earendil-works/pi-roam/v1/web";
import { useCallback, useEffect, useRef, useState } from "react";
import { Home, type Snapshot } from "./contract.ts";
import { BookOpen, ToneAlert, ToneButton, ToneInput, ToneTextarea } from "./dist/tone.js";
import s from "./home.module.css";
import type { Action, Memory, Page, Scope } from "./memory.ts";

export function MemoryPanel({ view, initial }: { view: Snapshot; initial?: string }) {
	const ref = useRef<HTMLDialogElement>(null);
	const [open, set] = useState(false);
	const [key, select] = useState("");
	const bots = view.directory.bots;
	const projects = new Map(
		bots.flatMap((b) => (b.folders.length === 1 ? b.folders.map((f) => [String(f.project), f.label] as const) : [])),
	);
	const scope: Scope = key.startsWith("b:")
		? { kind: "bot", id: key.slice(2) }
		: key.startsWith("p:")
			? { kind: "project", id: key.slice(2) }
			: { kind: "bunny", id: view.root };
	return (
		<>
			<ToneButton
				size="icon-sm"
				variant="ghost"
				aria-label="记忆"
				title="长期记忆"
				onClick={() => {
					select(initial && bots.some((b) => b.id === initial) ? "b:" + initial : "");
					set(true);
					ref.current?.showModal();
				}}
			>
				<BookOpen />
			</ToneButton>
			<dialog
				ref={ref}
				className={s.memory}
				aria-label="长期记忆"
				onClose={() => set(false)}
				onCancel={(e) => e.stopPropagation()}
			>
				<div className={s.folderTitle}>
					<strong>长期记忆</strong>
					<select className={s.scope} aria-label="记忆范围" value={key} onChange={(e) => select(e.target.value)}>
						<option value="">Bunny · 私人</option>
						{bots.map((b) => (
							<option key={b.id} value={"b:" + b.id}>
								{b.name ?? b.id} · 私有
							</option>
						))}
						{[...projects].map(([id, label]) => (
							<option key={id} value={"p:" + id}>
								{label} · 项目共享
							</option>
						))}
					</select>
					<ToneButton variant="ghost" size="sm" onClick={() => ref.current?.close()}>
						关闭
					</ToneButton>
				</div>
				{open && <Notebook key={view.root + key} view={view} scope={scope} />}
			</dialog>
		</>
	);
}
function Notebook({ view, scope }: { view: Snapshot; scope: Scope }) {
	const host = useHost();
	const [page, load] = useState<Page>();
	const [busy, wait] = useState(false);
	const [error, report] = useState("");
	const [query, search] = useState("");
	const [edit, choose] = useState<Memory>();
	const [title, name] = useState("");
	const [text, type] = useState("");
	const [confirm, ask] = useState("");
	const [identity, describe] = useState("");
	const [tab, show] = useState("有效");
	const { kind, id } = scope;
	const root = view.root;
	const request = useCallback(
		async (a: Action) => {
			wait(true);
			report("");
			try {
				const p = await host.root(
					async (ctx) => (await ctx.get(Home, {})).memory({ root, kind, scope: id, ...a }, ctx),
					BACKGROUND_CONTEXT,
				);
				load(p);
				if (a.op === "list" || a.op === "identity") describe(p.identity);
				ask("");
				if (["add", "edit", "forget"].includes(a.op)) {
					choose(undefined);
					name("");
					type("");
				}
			} catch {
				report("未完成。请检查敏感信息、内容长度和版本，刷新后重试。");
			} finally {
				wait(false);
			}
		},
		[host, root, kind, id],
	);
	useEffect(() => {
		void request({ op: "list" });
	}, [request]);
	const rows =
		page?.rows.filter(
			(m) =>
				(tab === "归档"
					? m.tags.includes("已归档")
					: !m.tags.includes("已归档") && m.tags.includes("待确认") === (tab === "待确认")) &&
				(m.title + " " + m.text + " " + m.source).toLowerCase().includes(query.trim().toLowerCase()),
		) ?? [];
	function update(m: Memory, op: string, flag?: boolean) {
		void request({ op, id: m.id, revision: m.revision, flag });
	}
	function start(m?: Memory) {
		choose(m);
		name(m?.title ?? "");
		type(m?.text ?? "");
	}
	return (
		<fieldset disabled={busy} className={s.notebook}>
			{error && <ToneAlert tone="destructive">{error}</ToneAlert>}
			<div className={s.inline}>
				<ToneInput
					aria-label="搜索记忆"
					placeholder="搜索标题、正文或来源"
					value={query}
					onChange={(e) => search(e.target.value)}
				/>
				<ToneButton variant="secondary" size="sm" onClick={() => request({ op: "list" })}>
					刷新
				</ToneButton>
			</div>
			{page && (
				<>
					<details>
						<summary>{kind === "project" ? "项目资料与读取权限" : "身份与自动记忆"}</summary>
						<ToneTextarea
							aria-label="身份说明"
							placeholder="长期职责或项目背景"
							value={identity}
							maxLength={800}
							onChange={(e) => describe(e.target.value)}
						/>
						<ToneButton size="sm" onClick={() => request({ op: "identity", text: identity })}>
							保存说明
						</ToneButton>
						<label>
							<input
								type="checkbox"
								checked={page.recall}
								onChange={(e) => request({ op: "recall", flag: e.target.checked })}
							/>
							自动回忆
						</label>
						{kind !== "project" ? (
							<label>
								<input
									type="checkbox"
									checked={page.capture}
									onChange={(e) => request({ op: "capture", flag: e.target.checked })}
								/>
								提取偏好和决定，确认后使用
							</label>
						) : (
							view.directory.bots
								.filter((b) => b.folders.length === 1 && b.folders[0]?.project === id)
								.map((b) => (
									<div key={b.id}>
										{[b.id, ...(b.engineering ? ["worker:" + b.id] : [])].map((target) => (
											<label key={target}>
												<input
													type="checkbox"
													checked={page.grants.includes(target)}
													onChange={(e) => request({ op: "grant", id: target, flag: e.target.checked })}
												/>
												{b.name} · {target === b.id ? "主聊天" : "执行任务"}
											</label>
										))}
									</div>
								))
						)}
					</details>
					<details>
						<summary>最近召回 · {page.last.length}</summary>
						{page.last.map((r) => (
							<p key={r.serial}>
								{new Date(r.at).toLocaleString()} · {r.who.slice(0, 12)} ·{" "}
								{r.ids
									.map((v) => {
										const [mid, rev] = v.split("@");
										return (page.rows.find((m) => m.id === mid)?.title ?? "已移除") + " v" + rev;
									})
									.join("、") || "未命中"}
							</p>
						))}
					</details>
					<div className={s.actions}>
						{["有效", "待确认", "归档"].map((t) => (
							<ToneButton
								size="sm"
								variant={tab === t ? "secondary" : "ghost"}
								key={t}
								onClick={() => {
									show(t);
									ask("");
								}}
							>
								{t}
							</ToneButton>
						))}
					</div>
					<ToneInput
						aria-label="记忆标题"
						placeholder="记忆标题"
						value={title}
						maxLength={200}
						onChange={(e) => name(e.target.value)}
					/>
					<ToneTextarea
						aria-label="记忆正文"
						placeholder="填写需要长期保留的事实或约定"
						maxLength={16000}
						value={text}
						onChange={(e) => type(e.target.value)}
					/>
					<div className={s.inline}>
						<ToneButton
							size="sm"
							disabled={!title.trim() || !text.trim()}
							onClick={() =>
								request({
									op: edit ? "edit" : "add",
									id: edit?.id,
									revision: edit?.revision,
									title,
									text,
									request: crypto.randomUUID(),
								})
							}
						>
							{edit ? "保存修改" : "添加记忆"}
						</ToneButton>
						{edit && (
							<ToneButton variant="ghost" size="sm" onClick={() => start()}>
								取消修改
							</ToneButton>
						)}
					</div>
					{!rows.length && (
						<p>
							{query
								? "没有匹配的记忆"
								: kind === "project"
									? "尚无记录。项目资料按授权范围召回。"
									: "暂无记录。可在主聊天中说“记住：……”"}
						</p>
					)}
					{rows.map((m) => (
						<article key={m.id}>
							<strong>
								{m.pinned ? "置顶 · " : ""}
								{m.title}
							</strong>
							{page.conflicts.some((g) => g.includes(m.id)) && <small> · 同名内容，待核对</small>}
							{m.text !== m.title && <p>{m.text}</p>}
							<small>
								{new Date(m.updatedAt).toLocaleString()} ·{" "}
								<span title={m.source}>
									{m.source.replace(/[a-f0-9-]{24,}/gi, (value) => value.slice(0, 8) + "…")}
								</span>{" "}
								· v{m.revision}
							</small>
							<div className={s.actions}>
								{tab === "待确认" && (
									<ToneButton size="sm" onClick={() => update(m, "approve")}>
										确认记住
									</ToneButton>
								)}
								<ToneButton size="sm" variant="ghost" onClick={() => start(m)}>
									编辑
								</ToneButton>
								<ToneButton size="sm" variant="ghost" onClick={() => update(m, "pin", !m.pinned)}>
									{m.pinned ? "取消置顶" : "置顶"}
								</ToneButton>
								<ToneButton
									size="sm"
									variant="ghost"
									onClick={() => update(m, tab === "归档" ? "restore" : "archive")}
								>
									{tab === "归档" ? "恢复" : "归档"}
								</ToneButton>
								<ToneButton size="sm" variant="ghost" onClick={() => update(m, "history")}>
									历史
								</ToneButton>
								<ToneButton
									size="sm"
									variant="ghost"
									onClick={() => (confirm === m.id ? update(m, "forget") : ask(m.id))}
								>
									{confirm === m.id ? "确认永久遗忘" : "遗忘"}
								</ToneButton>
							</div>
							{page.history
								.filter((v) => v.id === m.id)
								.map((v) => (
									<p key={v.revision}>
										v{v.revision} · {v.title} · {v.text}{" "}
										{v.revision !== m.revision && (
											<ToneButton
												size="sm"
												variant="ghost"
												onClick={() => start({ ...m, title: v.title, text: v.text })}
											>
												载入此版
											</ToneButton>
										)}
									</p>
								))}
						</article>
					))}
				</>
			)}
		</fieldset>
	);
}
