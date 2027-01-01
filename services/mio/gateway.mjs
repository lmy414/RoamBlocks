import { randomUUID } from "node:crypto";
import { dirname } from "node:path";
import { fileURLToPath } from "node:url";
import { attachmentCapabilities, attachmentSchema } from "./attachments.mjs";
import { desktopRoots } from "./desktop-roots.mjs";
import { expireApprovals, initOperations } from "./operations.mjs";
import { pickRootMethod, rootsFor, trustedRoots } from "./projects.mjs";
import { Runner } from "./runner.mjs";
import {
	arr,
	check,
	errors,
	Fault,
	id,
	int,
	methods,
	nullable,
	obj,
	page,
	register,
	str,
	validate,
} from "./schema.mjs";
import { fileSearch, searchFiles } from "./search.mjs";
import { Store } from "./store.mjs";
import { Watchers } from "./watch.mjs";

export const request = obj({ method: str(128), projectId: id, params: { type: "object" } }, [
	"method",
	"params",
]);
const records = [
	"project",
	"session",
	"attachment",
	"draft",
	"message",
	"task",
	"step",
	"memory",
	"memoryHistory",
	"model",
	"modelPolicy",
	"budget",
	"notification",
	"plan",
	"planRun",
	"approval",
	"signal",
	"source",
	"delivery",
	"node",
];
const topics = records.flatMap((kind) => [`${kind}.created`, `${kind}.changed`]);
export const event = obj({
	seq: int(1),
	projectId: nullable(id),
	type: { enum: [...topics, "job.progress", "memory.forgotten", "usage.changed", "workspace.changed"] },
	at: int(),
	data: obj({ id, revision: int(), kind: str(64), action: str(64) }, ["id"]),
});
register(
	"events.read",
	"按全局递增序号补读事件",
	page(),
	obj({ items: arr(event), cursor: int(), more: { type: "boolean" } }),
	({ store, params }) => {
		const after = params.after ?? 0;
		const limit = params.limit ?? 50;
		check(after <= store.cursor(), "游标超出当前账本，请重新同步", "CONFLICT");
		const items = store.events(after, limit + 1);
		const more = items.length > limit;
		if (more) items.pop();
		return { items, cursor: items.at(-1)?.seq ?? after, more };
	},
);
register(
	"service.status",
	"查询运行时和工作现场连接状态",
	obj({}),
	obj(
		{
			available: { type: "boolean" },
			reason: str(512),
			workspace: { type: "boolean" },
			cursor: int(),
			attachments: attachmentSchema,
		},
		["available", "workspace", "cursor", "attachments"],
	),
	({ service, store }) => ({
		...service.status(),
		workspace: !!service.workspace,
		cursor: store.cursor(),
		attachments: attachmentCapabilities(service.runtime),
	}),
);
export const workspaceEvent = obj({ id, kind: id, action: id });
export const payloads = {
	records: obj({ id, revision: int(1) }),
	"job.progress": obj({ id }),
	"memory.forgotten": obj({ id }),
	"usage.changed": obj({ id }),
	"workspace.changed": workspaceEvent,
};
export class Gateway {
	constructor({
		file,
		clock,
		workspace,
		runtime,
		release,
		receipts,
		trustedRoots: roots = [],
		browser,
		terminal,
		protectedPaths = [],
		desktop,
	}) {
		const protectedItems = [
			dirname(file),
			fileURLToPath(new URL(".", import.meta.url)),
			browser?.executable,
			terminal?.executable,
			...protectedPaths,
		];
		this.trustedRoots = trustedRoots(roots, protectedItems, !!desktop);
		this.store = new Store(file, clock);
		this.runtime = runtime;
		this.receipts = receipts;
		this.connections = new Set();
		this.listeners = new Set();
		this.methods = { ...methods, "search.files": fileSearch };
		this.streams = {};
		this.pending = new Set();
		this.revoking = new Map();
		try {
			if (desktop) {
				this.desktop = desktopRoots(this.store, desktop.pickRoot, protectedItems);
				this.desktopRuntime = desktop.runtime !== false;
				this.legacyRuntimeProjects = new Set(desktop.legacyRuntimeProjects);
			} else delete this.methods[pickRootMethod];
			this.runner = new Runner(this);
			initOperations(this, release);
			this.watchers = new Watchers(this);
			if (workspace) {
				for (const [name, spec] of Object.entries(workspace.contract.methods)) {
					check(
						name.startsWith("workspace.") && spec.capability && typeof spec.write === "boolean",
						"工作现场契约无效",
					);
					this.methods[name] = { ...spec, scope: "project", external: true };
				}
				this.streams = workspace.contract.streams;
				this.workspace = workspace.createWorkspace({
					browser,
					terminal,
					blockedBrowserOrigins: desktop?.blockedBrowserOrigins,
					roots: (pid) => rootsFor(this, pid),
					emit: (pid, type, data) => {
						check(type === "workspace.changed", "工作现场事件无效");
						validate(workspaceEvent, data);
						rootsFor(this, pid);
						this.store.transaction(() => this.store.emit(pid, type, data));
						this.publish();
					},
				});
			}
		} catch (e) {
			this.watchers?.close();
			this.runner?.dispose();
			this.store.close();
			throw e;
		}
	}
	status() {
		try {
			const status = this.runtime?.status();
			if (!status) return { available: false, reason: "运行时未连接" };
			if (status.available === true) return { available: true };
			// Only pass through the fixed Pi states, never adapter diagnostics.
			const reason = status.reason;
			return {
				available: false,
				reason: reason === "Pi 未连接" || reason === "Pi 无可用默认模型" ? reason : "运行时暂不可用",
			};
		} catch {
			return { available: false, reason: "运行时不可用" };
		}
	}
	publish() {
		for (const wake of this.listeners) wake();
	}
	track(promise) {
		this.pending.add(promise);
		promise.then(
			() => this.pending.delete(promise),
			() => this.pending.delete(promise),
		);
		return promise;
	}
	revoke(pid) {
		this.runner.revoke(pid);
		this.watchers.refresh();
		for (const connection of this.connections) if (connection.projectId === pid) connection.cancel();
		if (this.workspace) {
			const release = Promise.resolve(this.revoking.get(pid)).then(() => this.workspace.revoke(pid));
			this.revoking.set(pid, release);
			this.track(release);
			release.then(
				() => {
					if (this.revoking.get(pid) === release) this.revoking.delete(pid);
				},
				() => {},
			);
		}
	}
	authorize(input, spec) {
		check(spec, "接口不存在", "NOT_FOUND");
		const pid = input.projectId ?? null;
		check(spec.scope === "optional" || (spec.scope === "project") === !!pid, "项目范围不匹配");
		const project = pid ? this.store.get("project", pid, null) : null;
		if (spec.capability) {
			check(project?.permissions.includes(spec.capability), "缺少项目授权", "FORBIDDEN");
			rootsFor(this, pid);
			check(!this.revoking.has(pid), "现场正在释放或释放失败", "UNAVAILABLE");
		}
		validate(spec.params, input.params);
		return project;
	}
	dynamicRuntime(projectId) {
		return this.desktopRuntime && !this.legacyRuntimeProjects.has(projectId);
	}
	context(project, signal, requestId) {
		const projectId = project.id;
		return {
			projectId,
			actorId: "owner",
			roots: rootsFor(this, projectId),
			desktopProject: !!this.desktop && project.roots.length > 0,
			permissions: [...project.permissions],
			signal,
			requestId,
		};
	}
	async call(input, key, signal) {
		validate(request, input, "request");
		const spec = Object.hasOwn(this.methods, input.method) ? this.methods[input.method] : null;
		const project = this.authorize(input, spec);

		check(!this.switching || !spec.write, "版本切换中", "UNAVAILABLE");
		if (spec.write) validate(id, key, "Idempotency-Key");
		else check(!key, "读取请求无需幂等编号");
		check(!signal.aborted, "请求已取消", "CANCELLED");
		if (input.method === pickRootMethod) {
			check(!this.switching, "版本切换中", "UNAVAILABLE");
			const result = await this.desktop.pick(signal);
			validate(spec.result, result, "result");
			return result;
		}
		const store = this.store;
		if (/^(approval|release|watch)\./.test(input.method)) expireApprovals(this.store);
		const after = [];
		const ctx = {
			store,
			service: this,
			project,
			projectId: project?.id ?? null,
			params: input.params,
			requestId: key,
			afterCommit: (fn) => after.push(fn),
		};
		const version = project?.grantVersion ?? 0;
		const output = store.transaction(() => {
			if (spec.write) {
				const cached = store.claim(key, input, version);
				if (cached !== undefined) {
					check(!spec.external, "已处理，请重新读取现场", "CONFLICT");
					return cached;
				}
			}
			if (spec.external) return;
			const result = spec.handler(ctx, ctx.params);
			validate(spec.result, result, "result");
			if (spec.write) store.complete(key, result);
			return result;
		});
		if (spec.external) return this.external(input, spec, project, key, signal);
		for (const fn of after) fn();
		this.publish();
		return output;
	}
	async external(input, spec, project, key, signal) {
		const ctx = this.context(project, signal, key ?? randomUUID());
		let result;
		try {
			check(this.workspace, "工作现场未连接", "UNAVAILABLE");
			result =
				input.method === "search.files"
					? await searchFiles(this.workspace, input.params, ctx)
					: await this.workspace.call(input.method, input.params, ctx);
		} catch (e) {
			if (e instanceof Fault) throw e;
			if (Object.hasOwn(errors, e.code) && e.code !== "UNAUTHENTICATED")
				throw new Fault(e.code, "现场操作失败");
			throw e;
		}
		check(
			!signal.aborted && this.authorize(input, spec).grantVersion === project.grantVersion,
			"授权已变更",
			"CANCELLED",
		);
		validate(spec.result, result, "result");
		if (spec.write) this.store.transaction(() => this.store.complete(key, true));
		return result;
	}
	async close() {
		for (const connection of this.connections) connection.cancel();
		this.watchers.close();
		this.runner.dispose();
		const results = await Promise.allSettled([
			Promise.resolve().then(() => this.runtime?.close()),
			Promise.resolve().then(() => this.workspace?.close()),
		]);
		await Promise.allSettled([...this.pending]);
		this.store.close();
		if (results.some((r) => r.status === "rejected")) throw Error("适配器关闭失败");
	}
	wake() {
		this.runner.wake();
	}
	stop(id) {
		this.runner.stop(id);
	}
}
