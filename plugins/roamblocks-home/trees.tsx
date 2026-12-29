import { BACKGROUND_CONTEXT } from "@earendil-works/pi-roam/v1";
import { useHost } from "@earendil-works/pi-roam/v1/web";
import { useCallback, useEffect, useId, useRef, useState } from "react";
import { Home, type TreeView } from "./contract.ts";
import { ChevronDown, Layers, RotateCcw, ToneAlert, ToneButton, ToneInput, ToneSpinner, X } from "./dist/tone.js";
import s from "./home.module.css";

type Action = "list" | "ensure" | "use" | "create" | "release";

export function useTrees(root: string, botId?: string, projectId?: string, enter = false) {
	const host = useHost();
	const [state, set] = useState<{ key: string; view?: TreeView; pending?: boolean; error?: string }>();
	const key = JSON.stringify([root, botId, projectId, enter]);
	const seq = useRef(0);
	const run = useCallback(
		async (op: Action, id?: string, label?: string) => {
			if (!botId || !projectId) return;
			const stamp = ++seq.current;
			set((old) => ({ key, pending: true, view: old?.key === key ? old.view : undefined }));
			try {
				const view = await host.root(
					async (ctx) => (await ctx.get(Home, {})).tree({ root, botId, projectId, op, id, label }, ctx),
					BACKGROUND_CONTEXT,
				);
				if (seq.current !== stamp) return;
				if (view.problem) {
					set((old) => ({ key, view: old?.view, error: view.problem }));
					return;
				}
				set({ key, view });
				return true;
			} catch {
				if (seq.current === stamp) set({ key, error: "无法核对工作树，请检查项目授权、本机 Git 和目录后刷新。" });
			}
		},
		[botId, projectId, key, root, host],
	);
	useEffect(() => {
		void run(enter ? "ensure" : "list");
		return () => {
			seq.current++;
		};
	}, [run, enter]);
	return {
		run,
		...(state?.key === key ? state : { pending: !!botId && !!projectId, view: undefined, error: undefined }),
	};
}

type Trees = ReturnType<typeof useTrees>;

export function TreePicker({
	trees,
	selected,
	onPick,
	disabled,
}: {
	trees: Trees;
	selected: string;
	onPick: (id: string) => void;
	disabled: boolean;
}) {
	const { view, pending, error, run } = trees;
	if (error)
		return (
			<>
				<span role="alert">{error}</span>
				<ToneButton type="button" size="sm" onClick={() => void run("list")}>
					重试
				</ToneButton>
			</>
		);
	if (!view) return <ToneSpinner label="核对工作树…" />;
	return (
		<select
			className={s.scope}
			aria-label="交办工作树"
			value={selected}
			disabled={disabled || pending}
			onChange={(event) => onPick(event.target.value)}
		>
			{!view.rows.some((r) => r.id === "default") && <option value="default">新建默认工作树</option>}
			{selected !== "default" && !view.rows.some((r) => r.id === selected) && (
				<option disabled value={selected}>
					工作树已失效
				</option>
			)}
			{view.rows.map((r) => (
				<option key={r.id} value={r.id}>
					{r.label} · {r.branch.slice(-8)}
				</option>
			))}
		</select>
	);
}

export function TreeMenu({ trees }: { trees: Trees }) {
	const { view, pending, error, run } = trees;
	const [open, show] = useState(false);
	const [label, name] = useState("");
	const [request, renew] = useState(() => crypto.randomUUID());
	const [remove, ask] = useState<string>();
	const panel = useId();
	const holder = useRef<HTMLDivElement>(null);
	const trigger = useRef<HTMLButtonElement>(null);
	const active = view?.rows.find((r) => r.id === view.active);
	const status = view?.status;
	useEffect(() => {
		if (!open) return;
		function close(e: PointerEvent) {
			if (!holder.current?.contains(e.target as Node)) show(false);
		}
		document.addEventListener("pointerdown", close);
		function closeOnEscape(e: KeyboardEvent) {
			if (e.key !== "Escape") return;
			e.preventDefault();
			show(false);
			trigger.current?.focus();
		}
		document.addEventListener("keydown", closeOnEscape);
		return () => {
			document.removeEventListener("pointerdown", close);
			document.removeEventListener("keydown", closeOnEscape);
		};
	}, [open]);
	return (
		<div className={s.trees} ref={holder}>
			<ToneButton
				size="sm"
				variant="secondary"
				ref={trigger}
				aria-expanded={open}
				aria-controls={panel}
				aria-label="管理工作树"
				title={active?.label ?? "管理工作树"}
				onClick={() => {
					show(!open);
					ask(undefined);
					if (!open && !pending) void run("list");
				}}
			>
				<Layers />
				<span className={s.treeLabel}>{active ? active.label : pending ? "准备工作树…" : "选择工作树"}</span>
				{status && <span className={s.treeState}>{status.count ? `${status.count} 项改动` : "干净"}</span>}
				<ChevronDown />
			</ToneButton>
			{!open && error && (
				<span role="alert" className={s.treeIssue}>
					未就绪
				</span>
			)}
			{open && (
				<section id={panel} aria-label="项目工作树" className={s.treePanel}>
					<div className={s.treeRow}>
						<b>项目工作树</b>
						<ToneButton
							size="sm"
							variant="ghost"
							aria-label="刷新工作树"
							disabled={pending}
							onClick={() => void run("list")}
						>
							<RotateCcw />
						</ToneButton>
						<ToneButton
							size="sm"
							variant="ghost"
							aria-label="关闭工作树"
							onClick={() => {
								show(false);
								trigger.current?.focus();
							}}
						>
							<X />
						</ToneButton>
					</div>
					{pending && <ToneSpinner label="核对 Git 状态…" />}
					{error && (
						<ToneAlert live tone="destructive">
							{error}
						</ToneAlert>
					)}
					{view && !active && <span>当前会话未使用项目工作树。</span>}
					{view && !view.rows.some((r) => r.id === "default") && (
						<ToneButton size="sm" disabled={pending} onClick={() => void run("use", "default")}>
							启用默认工作树
						</ToneButton>
					)}
					{view?.rows.map((row) => (
						<div key={row.id} className={s.treeItem}>
							<div className={s.treeRow}>
								<b>{row.label}</b>
								{row === active ? (
									<span>当前</span>
								) : (
									<>
										<ToneButton
											size="sm"
											variant="secondary"
											disabled={pending}
											aria-label={`切换到${row.label}`}
											onClick={() => {
												ask(undefined);
												void run("use", row.id);
											}}
										>
											切换
										</ToneButton>
										{row.id !== "default" &&
											(row.inUse ? (
												<span>使用中</span>
											) : (
												<ToneButton
													size="sm"
													variant="ghost"
													disabled={pending}
													aria-label={`释放${row.label}`}
													onClick={() => ask(row.id)}
												>
													释放
												</ToneButton>
											))}
									</>
								)}
							</div>
							<code>{row.branch}</code>
							{row === active && status && (
								<>
									<span>
										基点 {row.base.slice(0, 8)} · 当前 {status.head.slice(0, 8)} · 新增 {status.ahead} 次提交
									</span>
									{status.count > 0 && (
										<details>
											<summary>查看 {status.count} 项改动</summary>
											<pre>{status.changes.join("\n")}</pre>
											{status.count > status.changes.length && (
												<span>只显示前 {status.changes.length} 项</span>
											)}
										</details>
									)}
								</>
							)}
							{remove === row.id && (
								<div className={s.treeRow}>
									<span>移除干净目录，保留分支？</span>
									<ToneButton size="sm" variant="ghost" disabled={pending} onClick={() => ask(undefined)}>
										取消
									</ToneButton>
									<ToneButton
										size="sm"
										disabled={pending}
										onClick={() => {
											ask(undefined);
											void run("release", row.id);
										}}
									>
										确认释放
									</ToneButton>
								</div>
							)}
						</div>
					))}
					<form
						className={s.treeRow}
						onSubmit={async (e) => {
							e.preventDefault();
							if (label.trim() && !pending && (await run("create", request, label.trim()))) name("");
						}}
					>
						<ToneInput
							value={label}
							onChange={(e) => {
								name(e.target.value);
								renew(crypto.randomUUID());
							}}
							disabled={pending}
							maxLength={32}
							aria-label="工作树名称"
							placeholder="工作树名称"
						/>
						<ToneButton
							size="sm"
							type="submit"
							disabled={pending || !label.trim() || view?.rows.some((r) => r.label === label.trim())}
						>
							新建并切换
						</ToneButton>
					</form>
					<span>
						从项目最近一次提交创建，未提交的改动留在原目录。切换只影响当前 Bot，已交办的任务保留原工作树。
					</span>
				</section>
			)}
		</div>
	);
}
