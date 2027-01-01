import { clean } from "../../coordinator/ledger.ts";
import { append } from "./chat.mjs";
import { traceSource } from "./delivery.mjs";
import { fields } from "./projects.mjs";
import {
	arr,
	bool,
	change,
	check,
	enumeration,
	id,
	int,
	list,
	nullable,
	obj,
	page,
	project,
	projectChange,
	register,
	revision,
	scoped,
	scopedChange,
	str,
	validate,
} from "./schema.mjs";
import { digest, fingerprint } from "./store.mjs";
import { assign, notify } from "./tasks.mjs";

const operation = enumeration("update", "rollback");
const release = obj({ current: str(80), previous: nullable(str(80)), next: nullable(str(80)) });
const approval = obj({
	...fields,
	kind: enumeration("task", "update", "rollback"),
	target: str(120),
	title: str(160),
	state: enumeration(
		"pending",
		"deferred",
		"rejected",
		"approved",
		"running",
		"failed",
		"uncertain",
		"expired",
	),
	reason: nullable(str(512)),
	expiresAt: int(),
	original: nullable(str(80)),
	grantVersion: int(),
});
const notification = obj({ ...fields, kind: str(64), target: id, text: str(512), read: bool });
register(
	"notification.list",
	"列出未读消息、审批、预算及任务回报",
	page({ unread: bool }),
	list(notification),
	(ctx) => ctx.store.page("notification", ctx.projectId, ctx.params, (n) => !ctx.params.unread || !n.read),
	scoped,
);
register("notification.inbox", "汇总所有项目和私人通知", page({ unread: bool }), list(notification), (ctx) =>
	ctx.store.page("notification", undefined, ctx.params, (n) => !ctx.params.unread || !n.read),
);
register(
	"notification.read",
	"标记通知为已读",
	obj(revision),
	notification,
	(ctx) => {
		const n = ctx.store.get("notification", ctx.params.id, ctx.projectId);
		return ctx.store.update("notification", n, { read: true }, ctx.params.revision);
	},
	scopedChange,
);
register(
	"approval.list",
	"查询授权与更新审批队列",
	page({ state: approval.properties.state }),
	list(approval),
	(ctx) =>
		ctx.store.page(
			"approval",
			ctx.projectId,
			ctx.params,
			(a) => !ctx.params.state || a.state === ctx.params.state,
		),
	scoped,
);
register("approval.inbox", "汇总待处理审批", page(), list(approval), (ctx) =>
	ctx.store.page("approval", undefined, ctx.params, (a) =>
		["pending", "deferred", "uncertain"].includes(a.state),
	),
);
export function expireApprovals(store) {
	const expired = store.all(
		"approval",
		undefined,
		(a) => ["pending", "deferred"].includes(a.state) && a.expiresAt <= store.now(),
	);
	if (!expired.length) return;
	store.transaction(() => {
		for (const a of expired) {
			store.update("approval", a, { state: "expired", reason: "审批已过期" });
			if (a.kind === "task") {
				const source = store.get("signal", a.target, a.projectId);
				if (source.state === "pending" && source.approvalId === a.id)
					store.update("signal", source, { state: "rejected" });
			}
		}
	});
}
function approvalFor(store, projectId, fields) {
	const a = store.add("approval", projectId, {
		...fields,
		state: "pending",
		reason: null,
		expiresAt: store.now() + 86400000,
	});
	notify(store, projectId, "approval", a.id, `待审批 ${a.title}`);
	return a;
}
const channel = enumeration("feedback", "inspection", "issue", "manual", "directory");
const nodeSettings = {
	name: str(120),
	channel,
	enabled: bool,
	action: enumeration("collect", "review", "dispatch"),
	criteria: str(2000),
};
const nodeFields = { ...fields, ...nodeSettings, reply: bool, lastAt: nullable(int()), count: int() };
const node = obj({ ...nodeFields, localCollection: enumeration(true) }, Object.keys(nodeFields));
const nodeList = list(node);
const localChannels = new Set(["manual", "feedback", "directory"]);

function localNodeGrant(store, nodeId) {
	return store.db.prepare("SELECT version FROM local_collection WHERE node=?").get(nodeId)?.version;
}
function setLocalNodeGrant(store, nodeId, version) {
	store.db.prepare("INSERT OR REPLACE INTO local_collection VALUES(?,?)").run(nodeId, version);
}
export function canWatchNode(service, project, node) {
	if (project.state !== "active") return false;
	const grant = localNodeGrant(service.store, node.id);
	if (grant !== undefined)
		return (
			!!service.desktop?.owns(project.id) &&
			grant === project.grantVersion &&
			!node.enabled &&
			localChannels.has(node.channel) &&
			node.action === "collect" &&
			!node.reply
		);
	return node.enabled && project.loops.collection && project.permissions.includes("watch");
}
function viewNode(ctx, node) {
	if (localNodeGrant(ctx.store, node.id) === undefined) return node;
	return { ...node, localCollection: true, enabled: canWatchNode(ctx.service, ctx.project, node) };
}
export function revokeLocalNode(store, nodeId) {
	if (localNodeGrant(store, nodeId) !== undefined) setLocalNodeGrant(store, nodeId, 0);
}
const signal = obj({
	...fields,
	nodeId: id,
	source: id,
	subject: id,
	kind: enumeration("defect", "feature", "question"),
	title: str(120),
	text: str(4000),
	state: enumeration("collected", "pending", "assigned", "rejected"),
	taskId: nullable(id),
	approvalId: nullable(id),
	related: arr(id),
	criteria: str(2000),
});
function authorized(ctx) {
	check(
		ctx.project.state === "active" &&
			ctx.project.permissions.includes("watch") &&
			ctx.project.loops.collection,
		"项目监听未启用",
		"FORBIDDEN",
	);
}
function checkNode(ctx, p) {
	check(p.name.trim() && p.criteria.trim(), "缺少节点名称或验收条件");
	if (p.localCollection) {
		check(
			ctx.service.desktop?.owns(ctx.projectId) && ctx.project.state === "active",
			"仅活动的本机桌面项目可配置本地收集",
			"FORBIDDEN",
		);
		check(
			localChannels.has(p.channel) && p.action === "collect" && !p.reply,
			"本地收集不允许自动派发、审批或回访",
			"FORBIDDEN",
		);
		if (p.enabled && p.channel === "directory") {
			check(ctx.project.roots.length, "请先通过本机目录选择器授权项目目录");
			for (const path of ctx.project.roots)
				check(ctx.service.desktop.valid(ctx.projectId, path), "目录未获桌面授权", "FORBIDDEN");
		}
	} else if (p.enabled) authorized(ctx);
	if (p.channel === "directory")
		check(p.action === "collect" && ctx.project.roots.length, "目录节点只允许收集授权目录事件");
	if (p.action === "dispatch")
		check(
			ctx.project.permissions.includes("execute") && ctx.project.loops.development,
			"缺少自动派发权限",
			"FORBIDDEN",
		);
}
register(
	"node.list",
	"查询项目监听节点及最近活动",
	page(),
	obj({ ...nodeList.properties, localCollectionAvailable: enumeration(true) }, nodeList.required),
	(ctx) => {
		const page = ctx.store.page("node", ctx.projectId, ctx.params);
		return {
			...page,
			items: page.items.map((n) => viewNode(ctx, n)),
			...(ctx.service.desktop?.owns(ctx.projectId) && { localCollectionAvailable: true }),
		};
	},
	project,
);
register(
	"node.create",
	"设置监听渠道和缺陷派发规则",
	obj({ ...nodeSettings, reply: bool, localCollection: enumeration(true) }, Object.keys(nodeSettings)),
	node,
	(ctx) => {
		checkNode(ctx, ctx.params);
		ctx.afterCommit(() => ctx.service.watchers.refresh());
		const { localCollection, ...settings } = ctx.params;
		const node = ctx.store.add("node", ctx.projectId, {
			reply: false,
			...settings,
			// Older services must see local nodes as disabled, even with legacy watch permission.
			enabled: !localCollection && settings.enabled,
			lastAt: null,
			count: 0,
		});
		if (localCollection)
			setLocalNodeGrant(ctx.store, node.id, settings.enabled ? ctx.project.grantVersion : 0);
		return viewNode(ctx, node);
	},
	projectChange,
);
register(
	"node.update",
	"编辑或暂停指定监听节点",
	obj({ ...revision, ...nodeSettings, reply: bool, localCollection: enumeration(true) }, [
		...Object.keys(revision),
		...Object.keys(nodeSettings),
	]),
	node,
	(ctx) => {
		const n = ctx.store.get("node", ctx.params.id, ctx.projectId);
		checkNode(ctx, ctx.params);
		ctx.afterCommit(() => ctx.service.watchers.refresh());
		const { localCollection, ...settings } = ctx.params;
		check(
			!!localCollection === (localNodeGrant(ctx.store, n.id) !== undefined),
			"不能更改节点的授权方式",
			"FORBIDDEN",
		);
		const next = ctx.store.update(
			"node",
			n,
			{ ...settings, enabled: !localCollection && settings.enabled },
			settings.revision,
		);
		if (localCollection) {
			const version = settings.enabled ? ctx.project.grantVersion : 0;
			setLocalNodeGrant(ctx.store, n.id, version);
			return viewNode(ctx, next);
		}
		if (n.reply !== next.reply || n.channel !== next.channel || n.enabled !== next.enabled) {
			for (const source of ctx.store.all(
				"source",
				ctx.projectId,
				(r) => r.nodeId === n.id && r.followup === "pending",
			)) {
				const delivery = ctx.store.get("delivery", source.deliveryId, ctx.projectId);
				ctx.store.update("delivery", delivery, { state: "revoked" });
				ctx.store.update("source", source, { followup: "unauthorized", deliveryId: null });
			}
		}
		return next;
	},
	projectChange,
);
register(
	"watch.list",
	"查看监听证据、来源和关联委托",
	page({ nodeId: id }),
	list(signal),
	(ctx) =>
		ctx.store.page(
			"signal",
			ctx.projectId,
			ctx.params,
			(s) => !ctx.params.nodeId || ctx.params.nodeId === s.nodeId,
		),
	project,
);
function dispatch(ctx, s) {
	const { store, projectId } = ctx;
	const main = store.all("session", projectId, (x) => x.role === "main")[0];
	const task = assign(
		ctx,
		{ originId: main.id, title: s.title, text: s.text, criteria: s.criteria, write: false },
		s.id,
	);
	const planner = store.all("session", projectId, (x) => x.role === "planner")[0];
	append(store, planner, "system", `已派发 ${s.title}`, { taskId: task.id });
	return store.update("signal", s, { state: "assigned", taskId: task.id });
}
register(
	"watch.ingest",
	"接收项目反馈，按来源去重、按问题合单",
	obj({
		nodeId: id,
		source: id,
		subject: id,
		kind: signal.properties.kind,
		title: str(120),
		text: str(4000),
	}),
	signal,
	(ctx) => {
		const { store, projectId, params: p } = ctx;
		const n = store.get("node", p.nodeId, projectId);
		const localCollection = localNodeGrant(store, n.id) !== undefined;
		check(
			canWatchNode(ctx.service, ctx.project, n) && n.channel !== "directory",
			"节点未获授权、已停用或仅接受目录事件",
			"FORBIDDEN",
		);
		check(p.text.trim() && p.title.trim(), "缺少反馈内容");
		const key = digest(JSON.stringify([projectId, n.id, p.source]));
		const previous = store.db.prepare("SELECT hash,signal FROM intake WHERE id=?").get(key);
		if (previous) {
			check(previous.hash === fingerprint(p), "来源编号已被其他事件使用", "CONFLICT");
			const prior = store.get("signal", previous.signal, projectId);
			if (!store.has("source", key)) traceSource(store, ctx.project, n, p, prior, key);
			return prior;
		}
		const listener = store.all("session", projectId, (s) => s.role === "listener")[0];
		append(store, listener, "system", `${p.title}\n${p.text}`);
		store.update("node", n, { lastAt: store.now(), count: n.count + 1 });
		const related = store.all(
			"signal",
			projectId,
			(s) =>
				s.subject === p.subject &&
				s.kind === p.kind &&
				s.state !== "rejected" &&
				(localNodeGrant(store, s.nodeId) !== undefined) === localCollection,
		)[0];
		let result;
		if (related) {
			check(related.related.length < 100, "同一问题的来源过多", "LIMIT");
			result = store.update("signal", related, { related: [...related.related, p.source] });
		} else {
			result = store.add("signal", projectId, {
				...p,
				text: clean(p.text),
				related: [p.source],
				criteria: n.criteria,
				state: "collected",
				taskId: null,
				approvalId: null,
			});
			if (!localCollection && p.kind === "defect" && n.action === "dispatch") result = dispatch(ctx, result);
			else if (!localCollection && n.action !== "collect" && p.kind !== "question") {
				const a = approvalFor(store, projectId, {
					kind: "task",
					target: result.id,
					title: p.title,
					original: null,
					grantVersion: ctx.project.grantVersion,
				});
				result = store.update("signal", result, { state: "pending", approvalId: a.id });
			} else notify(store, projectId, "watch", result.id, p.title);
		}
		traceSource(store, ctx.project, n, p, result, key);
		store.db.prepare("INSERT INTO intake VALUES(?,?,?)").run(key, fingerprint(p), result.id);
		return result;
	},
	projectChange,
);

function version(service) {
	check(service.release, "未配置版本适配器", "UNAVAILABLE");
	let version;
	try {
		version = service.release.status();
	} catch (e) {
		if (e.code) throw e;
		check(false, "版本信息不可用", "UNAVAILABLE");
	}
	validate(release, version);
	return version;
}
register("release.status", "核对可用版本、当前版本和回退目标", obj({}), release, (ctx) =>
	version(ctx.service),
);
register(
	"release.request",
	"对当前版本和目标版本发起审批",
	obj({ kind: operation, target: str(80) }),
	approval,
	(ctx) => {
		const { service, store, params: p } = ctx;
		const v = version(service);
		check(
			p.target === (p.kind === "update" ? v.next : v.previous) && p.target !== v.current,
			"版本目标已变化",
			"CONFLICT",
		);
		check(
			!store.all("approval", null, (a) => ["pending", "running", "deferred", "uncertain"].includes(a.state))
				.length,
			"已有版本审批",
			"CONFLICT",
		);
		return approvalFor(store, null, {
			...p,
			title: p.kind === "update" ? `升级至 ${p.target}` : `回退至 ${p.target}`,
			original: v.current,
			grantVersion: 0,
		});
	},
	change,
);
function applyRelease(ctx, a) {
	const { store, service } = ctx;
	const current = version(service);
	check(
		current.current === a.original && a.target === (a.kind === "update" ? current.next : current.previous),
		"版本目标已变化",
		"CONFLICT",
	);
	check(
		!service.runner.running.size &&
			!store.all("message", undefined, (m) => ["running", "uncertain"].includes(m.state)).length &&
			!store.all("task", undefined, (t) => ["running", "reviewing", "uncertain"].includes(t.state)).length,
		"仍有未核实的任务",
		"CONFLICT",
	);
	const next = store.update("approval", a, { state: "running" });
	ctx.afterCommit(() => {
		service.switching = true;
		const work = async () => {
			let state = "uncertain";
			let reason = "等待版本回执核对";
			try {
				const receipt = await service.release.switch({
					id: a.id,
					kind: a.kind,
					from: a.original,
					target: a.target,
				});
				const v = version(service);
				if (
					receipt?.id === a.id &&
					receipt.current === a.target &&
					v.current === a.target &&
					v.previous === a.original
				) {
					state = "approved";
					reason = null;
				} else if (v.current === a.original && receipt?.failed === true) {
					state = "failed";
					reason = "操作失败，保留原版本";
				}
			} catch {
				reason = "等待版本回执核对";
			}
			store.transaction(() => {
				store.update("approval", next, { state, reason });
				notify(store, null, "approval", a.id, state === "approved" ? "版本回执已核对" : reason);
			});
			service.switching = false;
			service.publish();
			service.wake();
		};
		service.track(work());
	});
	return next;
}
register(
	"approval.decide",
	"站长批准、拒绝或稍后处理原提案",
	obj({ ...revision, decision: enumeration("approve", "reject", "defer") }),
	approval,
	(ctx) => {
		const { params: p, store, projectId } = ctx;
		const a = store.get("approval", p.id, projectId);
		check(
			a.revision === p.revision && ["pending", "deferred"].includes(a.state) && a.expiresAt > store.now(),
			"审批已处理、过期或变更",
			"CONFLICT",
		);
		let source;
		if (a.kind === "task") {
			authorized(ctx);
			check(a.grantVersion === ctx.project.grantVersion, "授权已变化", "CONFLICT");
			source = store.get("signal", a.target, projectId);
			const n = store.get("node", source.nodeId, projectId);
			check(
				n.enabled && n.action !== "collect" && n.criteria === source.criteria && source.state === "pending",
				"节点或审批已失效",
				"CONFLICT",
			);
		}
		if (p.decision === "approve") {
			if (!source) return applyRelease(ctx, a);
			dispatch(ctx, source);
		} else if (p.decision === "reject" && source) store.update("signal", source, { state: "rejected" });
		return store.update("approval", a, {
			state: { approve: "approved", reject: "rejected", defer: "deferred" }[p.decision],
		});
	},
	scopedChange,
);
register(
	"release.reconcile",
	"按当前版本和原回执核对中断的切换",
	obj(revision),
	approval,
	(ctx) => {
		const a = ctx.store.get("approval", ctx.params.id, null);
		check(a.state === "uncertain" && a.revision === ctx.params.revision, "无待核实操作", "CONFLICT");
		const receipt = ctx.service.release?.readReceipt?.({
			id: a.id,
			kind: a.kind,
			from: a.original,
			target: a.target,
		});
		check(receipt && receipt.id === a.id, "缺少原操作的有效回执", "UNAVAILABLE");
		const v = version(ctx.service);
		check(
			receipt.current === v.current && receipt.failed === (v.current === a.original),
			"回执与版本不匹配",
			"CONFLICT",
		);
		check(
			v.current === a.original || (v.current === a.target && v.previous === a.original),
			"版本回执不符",
			"CONFLICT",
		);
		return ctx.store.update("approval", a, {
			state: v.current === a.target ? "approved" : "failed",
			reason: v.current === a.target ? null : "原版本保留",
		});
	},
	change,
);
export function initOperations(service, release) {
	service.release = release;
	service.store.transaction(() => {
		service.store.db.exec(
			`CREATE TABLE IF NOT EXISTS intake(id TEXT PRIMARY KEY,hash TEXT NOT NULL,signal TEXT NOT NULL);
			CREATE TABLE IF NOT EXISTS local_collection(node TEXT PRIMARY KEY,version INTEGER NOT NULL);`,
		);
		for (const a of service.store.all("approval", null, (a) => a.state === "running"))
			service.store.update("approval", a, { state: "uncertain", reason: "服务中断，待核对版本回执" });
	});
}
