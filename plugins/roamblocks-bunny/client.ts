import { BACKGROUND_CONTEXT, type SessionId, withAbortSignal } from "@earendil-works/pi-roam/v1";
import { useHost } from "@earendil-works/pi-roam/v1/web";
import { useCallback, useEffect, useLayoutEffect, useMemo, useState } from "react";
import { type Command, type Dashboard, Manager } from "./contract.ts";

type View = { data?: Dashboard; error?: string; busy: boolean };

export function useManager(session: SessionId): View & {
	refresh: () => void;
	run: (command: Command) => Promise<void>;
} {
	const host = useHost();
	const visit = useMemo(() => ({ session, controller: new AbortController(), read: 0, writing: false }), [session]);
	const [state, setState] = useState<{ visit: typeof visit; view: View }>();

	useLayoutEffect(() => {
		const controller = new AbortController();
		visit.controller = controller;
		return () => controller.abort();
	}, [visit]);

	const refresh = useCallback(() => {
		const { signal } = visit.controller;
		if (signal.aborted) return;
		const read = ++visit.read;
		setState((last) => ({
			visit,
			view: { ...(last?.visit === visit ? last.view : {}), busy: true },
		}));
		const context = withAbortSignal(signal, BACKGROUND_CONTEXT);
		void host
			.root(async (ctx) => (await ctx.get(Manager, { session })).read({}, ctx), context)
			.then(
				(data) => {
					if (!signal.aborted && read === visit.read) setState({ visit, view: { data, busy: visit.writing } });
				},
				() => {
					if (!signal.aborted && read === visit.read) {
						setState({ visit, view: { error: "读取总管失败，请核对会话权限后刷新。", busy: visit.writing } });
					}
				},
			);
	}, [host, session, visit]);

	useEffect(() => {
		refresh();
	}, [refresh]);

	const run = useCallback(
		async (command: Command) => {
			const { signal } = visit.controller;
			if (signal.aborted) throw new Error("会话已切换，请重新操作。");
			if (visit.writing) throw new Error("上一项操作仍在处理中。");
			visit.writing = true;
			setState((last) => ({
				visit,
				view: { ...(last?.visit === visit ? last.view : {}), busy: true },
			}));
			const context = withAbortSignal(signal, BACKGROUND_CONTEXT);
			try {
				await host.root(async (ctx) => (await ctx.get(Manager, { session })).run(command, ctx), context);
			} catch {
				throw new Error("操作未确认，请刷新后核对权限、启用状态和记录版本。");
			} finally {
				visit.writing = false;
				if (!signal.aborted) refresh();
			}
		},
		[host, session, visit, refresh],
	);

	return { ...(state?.visit === visit ? state.view : { busy: true }), refresh, run };
}
