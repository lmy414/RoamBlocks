import {
	allow,
	type Context,
	constant,
	deny,
	type FacetHost,
	forbidden,
	invalid,
	type PersonId,
	type PiRoamPrincipal,
	until,
} from "@earendil-works/pi-roam/v1";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import { WorkerRuntime, withChordHost } from "@earendil-works/pi-roam/v1/worker";
import { SessionHarness } from "@earendil-works/pi-roam/v1/worker/harness";
import { Capture } from "./capture.ts";
import { type Command, type Dashboard, ManagerWorker } from "./contract.ts";
import { Memories } from "./memory.ts";
import { soleOwner } from "./memory-tools.ts";
import type { Coordinator, Store } from "./worker.ts";
import { TaskTrees } from "./worktree.ts";

function snapshot({ queue, spaces, db }: Store, capture: NonNullable<Dashboard["capture"]>): Dashboard {
	const tasks = queue.list();
	return {
		enabled: true,
		capture,
		spaces: spaces.spaceList(),
		tasks,
		events: Object.fromEntries(tasks.map(({ id }) => [id, queue.events(id)])),
		memories: new Memories(db).all(),
		trees: new TaskTrees(db).list(),
	};
}

function apply({ queue, spaces, db }: Store, main: number, person: PersonId, command: Command) {
	switch (command.kind) {
		case "capture":
			new Capture(db).set(main, person, command.enabled);
			break;
		case "acceptCandidate":
			new Capture(db).accept(main, person, {
				id: command.id,
				title: command.title,
				text: command.text,
				...(command.space === undefined ? {} : { space: command.space }),
			});
			break;
		case "discardCandidate":
			new Capture(db).discard(main, person, command.id);
			break;
		case "decide":
			queue.decide({ ...command, person });
			break;
		case "space":
			spaces.spaceCreate(command);
			break;
		case "link":
			if (command.remove && !spaces.spaceGet(command.id).sessions.includes(command.session)) {
				throw new Error("当前事项没有该关联。");
			}
			spaces.link(command);
			break;
		case "remember":
			new Memories(db).add({ ...command, source: "owner" });
			break;
		case "edit":
			new Memories(db).update(command);
			break;
		case "forget":
			new Memories(db).forget(command);
			break;
		case "merge":
			new Memories(db).merge(command);
			break;
	}
}

async function captureAvailable(coordinator: Coordinator, main: number, person: PersonId, ctx: Context) {
	const open = coordinator.harness.value;
	function live() {
		const here = open?.objects?.here;
		const info = here?.info.value;
		return (
			open === coordinator.harness.value &&
			!open?.closing &&
			here?.state.value.kind === "live" &&
			info?.present &&
			info.private &&
			info.kind === SessionWorkspace.name &&
			info.workspace === coordinator.session &&
			coordinator.main(main) &&
			coordinator.enabled()
		);
	}
	if (!live()) return false;
	const authorized = await soleOwner(coordinator.session, person, ctx).catch(() => false);
	ctx.abortSignal?.throwIfAborted();
	return authorized && live();
}

export function installManagement(
	host: FacetHost<PiRoamPrincipal>,
	source: Coordinator | (() => Coordinator | undefined),
) {
	host.serve(
		ManagerWorker,
		({ session }, _principal, _admitted, self) => {
			const harness = self.registry(SessionHarness);
			const runtime = self.registry(WorkerRuntime);
			// Remote handlers do not inherit the harness context used by the memory tools.
			const availableTo = (coordinator: Coordinator, main: number, person: PersonId, ctx: Context) =>
				captureAvailable(coordinator, main, person, withChordHost(runtime.value.host, ctx));
			async function current(ctx: Context) {
				await until(harness, (value) => value !== undefined, ctx);
				const coordinator = typeof source === "function" ? source() : source;
				if (!coordinator) throw forbidden("总管尚未就绪。");
				await coordinator.ready(ctx);
				ctx.abortSignal?.throwIfAborted();
				const main = coordinator.currentMain();
				if (session !== coordinator.session || main === undefined) {
					throw forbidden("当前总管主对话不可用。");
				}
				return { coordinator, main };
			}

			return {
				read: async ({ person }, ctx) => {
					const { coordinator, main } = await current(ctx);
					const available = coordinator.enabled() && (await availableTo(coordinator, main, person, ctx));
					if (!coordinator.enabled()) {
						return { enabled: false, spaces: [], tasks: [], events: {}, memories: [], trees: [] };
					}
					if (!coordinator.main(main)) throw forbidden("总管主对话已切换，请刷新。");
					return coordinator.use((store) => {
						const capture = available
							? { available, ...new Capture(store.db).state(main, person) }
							: { available: false, enabled: false, candidates: [] };
						return snapshot(store, capture);
					});
				},
				run: async ({ person, command }, ctx) => {
					const { coordinator, main } = await current(ctx);
					if (!coordinator.enabled()) throw forbidden("请先在当前主对话启用总管。");
					if (command.kind === "link" && command.session === session) throw forbidden("总管不能绑定自身。");
					if (
						(command.kind === "capture" ||
							command.kind === "acceptCandidate" ||
							command.kind === "discardCandidate") &&
						!(await availableTo(coordinator, main, person, ctx))
					) {
						throw forbidden("候选记忆仅限站长独享的私有主对话。");
					}
					try {
						await coordinator.use((store) => apply(store, main, person, command));
					} catch {
						throw invalid("args", "操作未完成，请刷新后核对参数、版本和任务状态。");
					}
					return null;
				},
			};
		},
		{
			admit: (_params, principal) => constant(principal.kind === "server" ? allow({}) : deny("仅限服务端调用。")),
		},
	);
}
