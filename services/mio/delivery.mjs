import { existsSync, lstatSync, readFileSync, realpathSync } from "node:fs";
import { isAbsolute, join, parse } from "node:path";
import { clean } from "../../coordinator/ledger.ts";
import { append } from "./chat.mjs";
import { fields } from "./projects.mjs";
import {
	arr,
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
	str,
	validate,
} from "./schema.mjs";
import { fingerprint } from "./store.mjs";
import { move, notify } from "./tasks.mjs";

const hash = { ...str(64), pattern: "^[0-9a-f]{64}$" };
const outcome = enumeration("verified", "failed");
const mode = enumeration("deliver", "publish", "followup");
const receipt = obj(
	{
		id,
		projectId: id,
		taskId: id,
		round: int(1),
		proof: hash,
		mode,
		outcome,
		evidence: str(2000),
		verifiedBy: enumeration("listener", "planner"),
		version: str(80),
		before: str(2000),
		after: str(2000),
		regression: str(2000),
	},
	["id", "projectId", "taskId", "round", "proof", "mode", "outcome", "evidence", "verifiedBy", "version"],
);
const delivery = obj({
	...fields,
	mode,
	taskId: id,
	round: int(1),
	head: nullable(str(64)),
	proof: hash,
	grantVersion: int(1),
	sourceId: nullable(id),
	state: enumeration("pending", "verified", "failed", "revoked"),
	receipt: nullable(receipt),
});
const sourceSchema = obj({
	...fields,
	nodeId: id,
	source: id,
	signalId: id,
	channel: str(32),
	taskId: nullable(id),
	followup: enumeration("waiting", "unauthorized", "pending", "failed", "verified"),
	deliveryId: nullable(id),
});
export function localReceipts(config) {
	validate(obj({ directory: str(2048), projects: arr(id) }), config);
	const { directory, projects } = config;
	check(
		isAbsolute(directory) &&
			realpathSync.native(directory) === directory &&
			parse(directory).root !== directory,
		"交付回执目录无效",
	);
	const root = lstatSync(directory, { bigint: true });
	check(root.isDirectory(), "交付回执目录无效");
	return {
		read(input) {
			check(projects.includes(input.projectId), "交付目录未授权该项目", "FORBIDDEN");
			const current = lstatSync(directory, { bigint: true });
			check(
				current.isDirectory() && current.ino === root.ino && current.dev === root.dev,
				"回执目录已变更",
				"FORBIDDEN",
			);
			const path = join(directory, `${input.id}.delivery.json`);
			check(existsSync(path), "尚未收到交付回执", "UNAVAILABLE");
			const info = lstatSync(path);
			check(info.isFile() && info.nlink === 1 && info.size <= 16384, "回执文件无效", "FORBIDDEN");
			try {
				return JSON.parse(readFileSync(path, "utf8"));
			} catch {
				check(false, "回执格式无效");
			}
		},
	};
}
function authorize(project, kind) {
	check(
		project.state === "active" &&
			project.loops.development &&
			project.loops.improvement &&
			project.loops.collection,
		"项目循环未启用",
		"FORBIDDEN",
	);
	for (const capability of ["watch", "review", "deliver", ...(kind === "deliver" ? [] : [kind])]) {
		check(project.permissions.includes(capability), "未获项目授权", "FORBIDDEN");
	}
}
function role(store, pid, role) {
	return store.all("session", pid, (s) => s.role === role && !s.taskId)[0];
}
function current(store, t) {
	return store
		.all("delivery", t.projectId, (d) => d.taskId === t.id && d.round === t.round && !d.sourceId)
		.at(-1);
}
function checkReview(t) {
	check(
		t.state === "acceptance" && t.verdict === "pass" && !t.paused && t.evidence,
		"等待独立审查通过",
		"CONFLICT",
	);
}
function request(store, project, t, kind, source = null) {
	authorize(project, kind);
	if (kind !== "followup") checkReview(t);
	const original = source
		? store.all("delivery", t.projectId, (d) => d.sourceId === source.id && d.round === t.round).at(-1)
		: current(store, t);
	if (original && original.grantVersion !== project.grantVersion && original.state === "pending")
		store.update("delivery", original, { state: "revoked" });
	else
		check(
			!original ||
				original.state === "failed" ||
				original.state === "revoked" ||
				(original.grantVersion !== project.grantVersion && original.state === "verified" && !source),
			"本轮已有交付申请或核验结果",
			"CONFLICT",
		);
	if (source) check(source.followup !== "verified", "来源已回访", "CONFLICT");
	const proof = fingerprint([
		t.id,
		t.projectId,
		t.round,
		t.head,
		t.branch,
		t.tree,
		t.sessionId,
		t.reviewSessionId,
		t.criteria,
		t.evidence,
		t.report,
		t.review,
		project.grantVersion,
		kind,
		source?.id ?? null,
		source?.nodeId ?? null,
		source?.source ?? null,
	]);
	const d = store.add("delivery", project.id, {
		mode: kind,
		taskId: t.id,
		round: t.round,
		head: t.head,
		proof,
		grantVersion: project.grantVersion,
		sourceId: source?.id ?? null,
		state: "pending",
		receipt: null,
	});
	const planner = role(store, t.projectId, "planner");
	append(store, planner, "system", `已准备核验请求 ${d.id}`, { taskId: t.id });
	if (source) store.update("source", source, { deliveryId: d.id, followup: "pending" });
	else move(store, t, { reason: "待核对交付回执" }, `等待核验 ${d.id}`, planner.id);
	return d;
}
export function prepareReviewed(store, project, t) {
	if (project.release !== "reviewed" || t.state !== "acceptance") return;
	if (
		project.loops.collection &&
		project.permissions.includes("watch") &&
		project.permissions.includes("deliver")
	)
		request(store, project, t, "deliver");
	else
		move(store, t, { reason: "等待交付授权" }, "缺少交付或监听授权", role(store, t.projectId, "planner").id);
}
export function requireDelivery(store, project, t) {
	if (
		!t.source &&
		project.release === "manual" &&
		!project.permissions.includes("deliver") &&
		!current(store, t)
	)
		return;
	const delivered = current(store, t);
	check(
		delivered?.state === "verified" && delivered.grantVersion === project.grantVersion,
		"交付尚未核实",
		"CONFLICT",
	);
}
export function traceSource(store, project, n, p, signal, key) {
	const record = store.add(
		"source",
		project.id,
		{
			nodeId: n.id,
			source: p.source,
			signalId: signal.id,
			channel: n.channel,
			followup: "waiting",
			deliveryId: null,
		},
		key,
	);
	if (signal.taskId)
		store.update("source", record, {
			followup: project.permissions.includes("followup") && n.reply ? "waiting" : "unauthorized",
		});
}
register(
	"watch.sources",
	"按节点、来源或任务查询独立反馈及回访状态",
	page({ nodeId: id, source: id, taskId: id }),
	list(sourceSchema),
	(ctx) => {
		const { store, projectId, params: p } = ctx;
		if (p.taskId) store.get("task", p.taskId, projectId);
		if (p.nodeId) store.get("node", p.nodeId, projectId);
		const data = store.page("source", projectId, p, (r) => {
			const signal = store.get("signal", r.signalId, projectId);
			return (
				(!p.nodeId || p.nodeId === r.nodeId) &&
				(!p.source || p.source === r.source) &&
				(!p.taskId || signal.taskId === p.taskId)
			);
		});
		return {
			...data,
			items: data.items.map((r) => {
				const signal = store.get("signal", r.signalId, projectId);
				const node = store.get("node", r.nodeId, projectId);
				const allowed =
					ctx.project.permissions.includes("followup") &&
					node.reply &&
					node.enabled &&
					node.channel === r.channel;
				return {
					...r,
					taskId: signal.taskId,
					followup:
						!allowed && r.followup !== "verified"
							? "unauthorized"
							: r.followup === "unauthorized"
								? "waiting"
								: r.followup,
				};
			}),
		};
	},
	project,
);
register(
	"delivery.list",
	"查询同一任务的交付、核验及各来源回访回执",
	page({ taskId: id }),
	list(delivery),
	(ctx) => {
		if (ctx.params.taskId) ctx.store.get("task", ctx.params.taskId, ctx.projectId);
		return ctx.store.page(
			"delivery",
			ctx.projectId,
			ctx.params,
			(d) => !ctx.params.taskId || ctx.params.taskId === d.taskId,
		);
	},
	project,
);
register(
	"delivery.request",
	"为已通过审查的任务准备交付或发布核验",
	obj({ ...revision, mode: enumeration("deliver", "publish") }),
	delivery,
	(ctx) => {
		const { store, params: p, project } = ctx;
		const t = store.get("task", p.id, project.id);
		check(t.revision === p.revision, "任务版本变化", "CONFLICT");
		if (project.release === "reviewed") check(p.mode === "deliver", "自动规则仅准备交付核验", "FORBIDDEN");
		return request(store, project, t, p.mode);
	},
	projectChange,
);
register(
	"delivery.followup",
	"仅为有回访授权的来源准备本机回执请求",
	obj(revision),
	delivery,
	(ctx) => {
		const { store, project, params: p } = ctx;
		const source = store.get("source", p.id, project.id);
		check(p.revision === source.revision, "来源已变更", "CONFLICT");
		const n = store.get("node", source.nodeId, project.id);
		check(n.enabled && n.reply && n.channel === source.channel, "来源没有回访授权", "FORBIDDEN");
		const signal = store.get("signal", source.signalId, project.id);
		check(signal.taskId, "来源未派发", "CONFLICT");
		const t = store.get("task", signal.taskId, project.id);
		check(
			t.state === "closed" && current(store, t)?.state === "verified",
			"原问题尚未核实或未验收",
			"CONFLICT",
		);
		return request(store, project, t, "followup", source);
	},
	projectChange,
);
register(
	"delivery.verify",
	"核实本机回执与任务、审查轮次和来源绑定",
	obj(revision),
	delivery,
	(ctx) => {
		const { store, params: p, project, service } = ctx;
		const d = store.get("delivery", p.id, project.id);
		authorize(project, d.mode);
		check(
			d.revision === p.revision && d.state === "pending" && d.grantVersion === project.grantVersion,
			"交付已处理或授权变化",
			"CONFLICT",
		);
		const t = store.get("task", d.taskId, project.id);
		check(t.round === d.round && t.head === d.head && !t.paused, "任务轮次或提交已变化", "CONFLICT");
		let source;
		if (d.sourceId) {
			source = store.get("source", d.sourceId, project.id);
			const n = store.get("node", source.nodeId, project.id);
			check(
				n.reply &&
					n.enabled &&
					n.channel === source.channel &&
					source.deliveryId === d.id &&
					t.state === "closed",
				"回访授权已变化",
				"FORBIDDEN",
			);
		} else checkReview(t);
		check(service.receipts, "未配置本机回执目录", "UNAVAILABLE");
		const entry = service.receipts.read(d);
		validate(receipt, entry);
		for (const k of ["evidence", "before", "after", "regression", "version"]) {
			if (entry[k])
				check(
					clean(entry[k]) === entry[k] &&
						!/密码|口令|凭据|密钥|令牌|password|secret|bearer|token|private key|https?:\/\//iu.test(entry[k]),
					"回执包含敏感内容",
					"INVALID_ARGUMENT",
				);
		}
		for (const key of ["id", "projectId", "taskId", "round", "mode", "proof"])
			check(entry[key] === d[key], "回执身份不匹配", "CONFLICT");
		check(
			entry.verifiedBy === (source ? "planner" : "listener") && entry.evidence.trim() && entry.version.trim(),
			"回执角色或依据不符",
			"CONFLICT",
		);
		if (!source && entry.outcome === "verified")
			check(
				entry.before?.trim() && entry.after?.trim() && entry.regression?.trim(),
				"缺少复现、复测或回归证据",
				"CONFLICT",
			);
		const result = store.update("delivery", d, {
			state: entry.outcome,
			receipt: { ...entry, evidence: clean(entry.evidence) },
		});
		const listener = role(store, t.projectId, "listener");
		if (source) {
			store.update("source", source, { followup: entry.outcome });
			append(
				store,
				listener,
				"system",
				`来源 ${source.id} 回访${entry.outcome === "verified" ? "已核实" : "失败"} · ${d.id}`,
				{ taskId: t.id },
			);
		} else {
			const text = entry.outcome === "verified" ? "交付已核实" : "交付核验失败";
			move(store, t, { reason: entry.outcome === "verified" ? null : text }, `${text} ${d.id}`, listener.id);
			append(store, listener, "system", `${text} ${d.id}`, { taskId: t.id });
			const reviewer = role(store, t.projectId, "reviewer");
			append(store, reviewer, "system", `复盘依据 ${d.id}`, { taskId: t.id });
		}
		if (entry.outcome === "failed")
			append(store, role(store, t.projectId, "planner"), "system", `跟进失败回执 ${d.id}`, { taskId: t.id });
		notify(
			store,
			t.projectId,
			"delivery",
			d.id,
			entry.outcome === "verified" ? "回执核对通过" : "核验失败，等待处理",
		);
		return result;
	},
	projectChange,
);
