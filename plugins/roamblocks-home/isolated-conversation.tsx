// Home 8044229 web.tsx:621-668,963-970,1044-1079 and navigation.tsx:169-220.
// Keep the desk, rail and Tone controls. Use a fresh, keyed view per selection and
// never persist a transcript or target sign-in. Only the server resolves the session.
import { BACKGROUND_CONTEXT, withAbortSignal } from "@earendil-works/pi-roam/v1";
import { useHost } from "@earendil-works/pi-roam/v1/web";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { type ProjectScope, type RunChat, RunConversation } from "./contract.ts";
import { ArrowUp, ToneAlert, ToneButton, ToneCard, ToneChatMessage, ToneSpinner, ToneTextarea } from "./dist/tone.js";
import s from "./home.module.css";
import { time } from "./progress.tsx";

export type Selection = ProjectScope & { id: string; label: string; binding: string };

export type RunDraft = { text: string; requestId: string; uncertain?: boolean };
const empty: RunDraft = { text: "", requestId: "" };
function draftKey(selected: Selection, revision: string) {
	return JSON.stringify([selected.root, selected.botId, selected.projectId, selected.id, selected.binding, revision]);
}

export function IsolatedConversation({ selected, drafts }: { selected: Selection; drafts: Map<string, RunDraft> }) {
	const host = useHost();
	const { label, ...target } = selected;
	const [chat, show] = useState<RunChat>();
	const [offline, disconnect] = useState(false);
	const [failure, warn] = useState("");
	const [pending, wait] = useState(false);
	// In-memory only. Do not reveal a previous draft until the exact instance and live
	// conversation have been verified again. A late acknowledgement cannot edit a new draft.
	const [draft, display] = useState<RunDraft>(empty);
	function write(next: RunDraft) {
		if (!chat) return;
		const key = draftKey(selected, chat.revision);
		if (next.text) drafts.set(key, next);
		else drafts.delete(key);
		display(next);
	}
	const [refresh, retry] = useState(0);
	const revalidate = useRef<number | undefined>(undefined);
	const revision = useRef<string>(undefined);
	const generation = useRef(0);
	const sending = useRef<AbortController | undefined>(undefined);
	const bottom = useRef<HTMLDivElement>(null);
	const pinned = useRef(true);
	const input = useRef<HTMLTextAreaElement>(null);
	function reconnect() {
		// Only this read may accept a new revision for the same registration. If it
		// fails, background retries must still match the last verified identity.
		disconnect(false);
		warn("");
		revalidate.current = ++generation.current;
		retry(generation.current);
	}
	useLayoutEffect(() => () => sending.current?.abort(), []);
	useEffect(() => {
		const controller = new AbortController();
		const { label: _, ...params } = selected;
		let timer = 0;
		// A cold reconnect verifies the OS listener. Back off while unavailable.
		let failures = 0;
		async function read() {
			if (controller.signal.aborted || generation.current !== refresh) return;
			const expected = revalidate.current === refresh ? undefined : revision.current;
			let delay: number;
			try {
				const signal = AbortSignal.any([controller.signal, AbortSignal.timeout(25000)]);
				const next = await host.root(
					async (ctx) => {
						const api = await ctx.get(RunConversation, params);
						signal.throwIfAborted();
						return api.read(expected ? { revision: expected } : {}, ctx);
					},
					withAbortSignal(signal, BACKGROUND_CONTEXT),
				);
				signal.throwIfAborted();
				if (generation.current !== refresh) return;
				if (!next.revision || (expected && expected !== next.revision)) throw Error();
				revision.current = next.revision;
				display(drafts.get(draftKey(selected, next.revision)) ?? empty);
				show(next);
				disconnect(false);
				failures = 0;
				delay = next.busy ? 1200 : 3000;
			} catch {
				if (controller.signal.aborted || generation.current !== refresh) return;
				sending.current?.abort();
				sending.current = undefined;
				wait(false);
				show(undefined);
				display(empty);
				disconnect(true);
				delay = 15000 * 2 ** Math.min(3, failures++);
			}
			revalidate.current = undefined;
			if (!controller.signal.aborted) timer = window.setTimeout(read, delay);
		}
		void read();
		return () => {
			controller.abort();
			window.clearTimeout(timer);
		};
	}, [host, selected, refresh, drafts]);
	useLayoutEffect(() => {
		if (chat && pinned.current) bottom.current?.scrollIntoView?.({ block: "end" });
	}, [chat]);
	async function act(stop = false) {
		if (sending.current || !chat || (stop ? !chat.busy || !chat.canStop : !draft.text.trim() || !chat.canSend))
			return;
		const controller = new AbortController();
		sending.current = controller;
		wait(true);
		warn("");
		if (!stop) write({ ...draft, uncertain: true });
		try {
			await host.root(
				async (ctx) => {
					const api = await ctx.get(RunConversation, target);
					controller.signal.throwIfAborted();
					if (stop) await api.stop({ revision: chat.revision }, ctx);
					else await api.send({ text: draft.text, requestId: draft.requestId, revision: chat.revision }, ctx);
				},
				withAbortSignal(AbortSignal.any([controller.signal, AbortSignal.timeout(20000)]), BACKGROUND_CONTEXT),
			);
			if (controller.signal.aborted) return;
			if (!stop) {
				write(empty);
				pinned.current = true;
			}
			input.current?.focus();
		} catch {
			if (stop && !controller.signal.aborted) warn("未确认停止，请核对运行状态。");
		} finally {
			if (sending.current === controller && !controller.signal.aborted) {
				sending.current = undefined;
				wait(false);
				retry(++generation.current);
			}
		}
	}
	return (
		<>
			<section
				className={s.feed}
				data-rb-isolated=""
				aria-label={label + " · 隔离会话"}
				onScroll={(e) => {
					const el = e.currentTarget;
					pinned.current = el.scrollHeight - el.scrollTop - el.clientHeight < 100;
				}}
			>
				<div className={s.column}>
					{offline ? (
						<ToneAlert tone="warning">
							隔离会话不可用，正在重新核对实例、工作树和授权。
							<ToneButton size="sm" variant="ghost" onClick={reconnect}>
								重新连接
							</ToneButton>
						</ToneAlert>
					) : !chat ? (
						<ToneSpinner label="正在连接隔离会话…" />
					) : (
						<>
							{chat.messages.map((m, index) => (
								<div className={s.message} key={String(index) + "-" + m.role} data-author={m.role}>
									{m.role === "tool" ? (
										<span className={s.byline}>{m.text}</span>
									) : (
										<ToneChatMessage
											role={m.role}
											timestamp={m.at ? time(m.at) : undefined}
											content={<span className={s.text}>{m.text}</span>}
										/>
									)}
								</div>
							))}
							{chat.busy && (
								<div className={s.byline}>
									<ToneSpinner size="sm" label="正在执行" />
									执行中
								</div>
							)}
							{!chat.busy && !chat.messages.length && <span className={s.byline}>还没有消息</span>}
							<div ref={bottom} />
						</>
					)}
				</div>
			</section>
			<footer className={s.column}>
				{failure && <ToneAlert tone="warning">{failure}</ToneAlert>}
				{!pending && draft.uncertain && (
					<ToneAlert tone="warning">未确认送达，已保留草稿。原文重试会沿用同一请求。</ToneAlert>
				)}
				{chat && !chat.canSend && <ToneAlert tone="warning">当前会话仅可查看。</ToneAlert>}
				<ToneCard className={s.composer} density="compact" radius="lg">
					<form
						data-mode="chat"
						onSubmit={(e) => {
							e.preventDefault();
							void act();
						}}
					>
						<ToneTextarea
							className={s.draft}
							surface="ghost"
							ref={input}
							rows={1}
							maxLength={16000}
							aria-label={"给" + label + "发送消息"}
							placeholder="给隔离会话发送消息…"
							value={draft.text}
							readOnly={pending || !chat?.canSend}
							onChange={(e) => write({ text: e.target.value, requestId: crypto.randomUUID() })}
							onKeyDown={(e) => {
								if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing && e.keyCode !== 229) {
									e.preventDefault();
									void act();
								}
							}}
						/>
						<div className={s.actions}>
							{chat?.busy && chat.canStop && (
								<ToneButton
									type="button"
									variant="ghost"
									size="sm"
									disabled={pending}
									onClick={() => void act(true)}
								>
									停止
								</ToneButton>
							)}
							<ToneButton
								type="submit"
								className={s.submit}
								size="icon-sm"
								aria-label="发送消息"
								disabled={!chat?.canSend || pending || !draft.text.trim()}
							>
								<ArrowUp />
							</ToneButton>
						</div>
					</form>
				</ToneCard>
			</footer>
		</>
	);
}
