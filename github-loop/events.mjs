import { createHash } from "node:crypto";

// 每分钟一次，最多 1920 次 GET/小时，给同一账号的其他工具留出配额。
const budget = 32;
const latest = "sort=updated&direction=desc";
const lists = {
	branches: "branches",
	issues: `issues?state=all&${latest}`,
	pulls: `pulls?state=all&${latest}`,
	comments: `issues/comments?${latest}`,
	inline: `pulls/comments?${latest}`,
	runs: "actions/runs",
};

function positive(value) {
	if (!Number.isSafeInteger(value) || value <= 0)
		throw Error("GitHub 编号无效");
	return value;
}

function oid(value) {
	if (typeof value !== "string" || !/^[a-f0-9]{40}$/.test(value))
		throw Error("Git SHA 无效");
	return value;
}

function iso(value) {
	if (typeof value !== "string") throw Error("缺少 GitHub 时间");
	return new Date(value).toISOString();
}

function digest(...values) {
	return createHash("sha256").update(JSON.stringify(values)).digest("hex");
}

function page(path, n) {
	return `${path}${path.includes("?") ? "&" : "?"}per_page=100&page=${positive(n)}`;
}

function rows(value) {
	if (!Array.isArray(value)) throw Error("GitHub 返回的列表无效");
	return value;
}

function threadNumber(url) {
	// 只取编号，不跟随响应中的链接。
	return positive(Number(/\/(?:issues|pulls)\/(\d+)$/.exec(url)?.[1]));
}

// Use the poller's full identity, not only updated_at. Labels and the body can
// change twice in the same second between admission and the locked assignment.
export function issueIdentity(row) {
	const at = iso(row.updated_at ?? row.submitted_at ?? row.created_at);
	return `issues:${positive(row.number)}:${digest(at, row.state, row.title, row.body, row.head?.sha ?? row.commit_id, row.draft, row.merged_at, row.labels)}`;
}

function discussion(ctx, job, row) {
	const { cursor, emit, reviews } = ctx;
	const { type } = job;
	if (type === "issues" && row.pull_request) return; // /pulls 还提供 head 和合并状态
	if (type === "reviews" && row.state === "PENDING") return;
	const kind =
		{ issues: "issue", pulls: "pr", reviews: "review" }[type] ?? "comment";
	const ticket = kind === "issue" || kind === "pr";
	const number = ticket
		? positive(row.number)
		: (job.number ?? threadNumber(row.issue_url ?? row.pull_request_url));
	const key = `${type}:${ticket ? number : positive(row.id)}`;
	const prev = cursor.seen[key];
	const at = iso(row.updated_at ?? row.submitted_at ?? row.created_at);
	const sha = row.head?.sha ?? row.commit_id;
	// 同一秒内也可能编辑正文、撤销审查或替换 PR 的 head。避免把正文写进标识符。
	const id =
		kind === "issue"
			? issueIdentity(row)
			: `${key}:${digest(at, row.state, row.title, row.body, sha, row.draft, row.merged_at, row.labels)}`;
	if (prev && (prev.id === id || prev.at > at)) return;
	const event = { id, kind, number, at, data: row };
	if (row.user?.login) event.actor = row.user.login;
	if (sha) event.sha = sha;
	if (row.head?.ref) event.branch = row.head.ref;
	if (ticket) {
		if (!["open", "closed"].includes(row.state))
			throw Error("Issue 或 PR 状态无效");
		if (row.merged_at) event.action = "merged";
		else if (row.state === "closed") event.action = "closed";
		else if (!prev) event.action = "opened";
		else if (prev.state === "closed") event.action = "reopened";
		else event.action = "updated";
		if (row.state === "open") cursor.open[number] = structuredClone(event);
		else delete cursor.open[number];
		// 已关闭的历史 PR 初次不逐个读取审查。以后变更时跳过关闭前的旧记录。
		if (kind === "pr" && (!job.initial || row.state === "open"))
			reviews(number, job.initial, prev?.at);
	} else if (kind === "review") {
		event.action = row.state.toLowerCase();
	} else {
		event.action =
			prev || row.updated_at > row.created_at ? "edited" : "created";
	}
	cursor.seen[key] = ticket ? { at, id, state: row.state } : { at, id };
	if (!job.initial && !(job.since && !prev && at <= job.since)) emit(event);
}

function runEvent(row) {
	const attempt = positive(row.run_attempt ?? 1);
	const action = row.conclusion ?? row.status;
	if (!action) throw Error("缺少工作流状态");
	const event = {
		id: `ci:${positive(row.id)}:${attempt}:${action}`,
		kind: "ci",
		action,
		at: iso(row.updated_at ?? row.created_at),
		data: row,
	};
	if (row.pull_requests?.length === 1)
		event.number = positive(row.pull_requests[0].number);
	if (row.head_sha) event.sha = row.head_sha;
	if (row.head_branch) event.branch = row.head_branch;
	const actor = row.triggering_actor?.login ?? row.actor?.login;
	if (actor) event.actor = actor;
	return event;
}

function workflow({ cursor, emit }, job, row) {
	const event = runEvent(row);
	const attempt = row.run_attempt ?? 1;
	const prev = cursor.runs[row.id];
	if (
		prev &&
		(attempt < prev.attempt ||
			(attempt === prev.attempt &&
				(prev.done || prev.id === event.id || prev.at > event.at)))
	)
		return;
	if (!job.initial) {
		// 列表仅给最新一次。如果两轮之间发生重跑，把尚未见到的终态一并补齐。
		const from = prev ? prev.attempt + Number(prev.done) : 1;
		if (from < attempt)
			cursor.pending.push({
				type: "attempt",
				id: row.id,
				from,
				until: attempt,
			});
		emit(event);
	}
	cursor.runs[row.id] = {
		id: event.id,
		at: event.at,
		attempt,
		done: Boolean(row.conclusion),
	};
}

function branch({ cursor }, job, row) {
	const name = row.name;
	if (!name || typeof name !== "string") throw Error("分支名称无效");
	// 分支名甚至可能为 __proto__。只把它当数据，不用于构造请求。
	const key = `ref:${name}`;
	const before = job.heads[key] ?? cursor.heads[key] ?? null;
	const after = oid(row.commit.sha);
	job.heads[key] = after;
	if (!job.initial && before !== after) {
		cursor.pending.push({
			type: before ? "compare" : "tip",
			name,
			before,
			after,
			page: 1,
		});
	}
}

function commit({ emit }, job, row, comparison) {
	const { name, before, after } = job;
	const forced = Boolean(before) && comparison !== "ahead";
	const sha = oid(row.sha);
	const event = {
		id: `commit:${digest(name, before, after, sha)}`,
		kind: "commit",
		branch: name,
		sha,
		action: forced ? "force_pushed" : before ? "pushed" : "created",
		at: iso(row.commit.committer?.date ?? row.commit.author?.date),
		data: { ...row, before, after, forced, comparison },
	};
	const actor = row.author?.login ?? row.committer?.login;
	if (actor) event.actor = actor;
	emit(event);
}

async function compare(ctx, job) {
	const { before, after } = job;
	let result;
	try {
		result = await ctx.api(
			page(`compare/${oid(before)}...${oid(after)}`, job.page),
		);
	} catch (error) {
		// 强推后旧对象可能已不可达，或新旧历史没有共同祖先。仍需核对新头。
		if (
			job.page !== 1 ||
			!(
				error.status === 404 ||
				/HTTP 404|No common ancestor/i.test(error.message)
			)
		)
			throw error;
		ctx.cursor.pending.push({ ...job, type: "tip", comparison: "unavailable" });
		return;
	}
	const commits = rows(result.commits);
	if (result.status === "behind") {
		// 回退到祖先时 GitHub 会给出空提交列表。
		if (result.merge_base_commit?.sha === after)
			commit(ctx, job, result.merge_base_commit, "behind");
		else ctx.cursor.pending.push({ ...job, type: "tip", comparison: "behind" });
		return;
	}
	if (!["ahead", "diverged"].includes(result.status) || !commits.length)
		throw Error("提交范围无效");
	const last = commits.at(-1).sha === after;
	const count = (job.page - 1) * 100 + commits.length;
	if (
		(!last && commits.length !== 100) ||
		(result.total_commits != null &&
			(last ? count !== result.total_commits : count >= result.total_commits))
	) {
		throw Error("提交范围不完整");
	}
	for (const row of commits) commit(ctx, job, row, result.status);
	if (!last) ctx.cursor.pending.push({ ...job, page: job.page + 1 });
}

async function scan(ctx, job) {
	const { type } = job;
	const { cursor } = ctx;
	const path =
		type === "reviews" ? `pulls/${positive(job.number)}/reviews` : lists[type];
	const result = await ctx.api(page(path, job.page));
	const items = rows(type === "runs" ? result.workflow_runs : result);
	let more = items.length === 100;
	for (const row of items) {
		if (type === "branches") branch(ctx, job, row);
		else if (type === "reviews") discussion(ctx, job, row);
		else {
			// 按远端时间倒序，整批翻完再推进水位。重叠两分钟处理同秒更新和翻页漂移。
			// 工作流按创建时间排序，GitHub 允许在创建后 30 天内重跑。
			const time = Date.parse(
				iso(
					type === "runs" ? row.created_at : (row.updated_at ?? row.created_at),
				),
			);
			job.max = Math.max(job.max ?? 0, time);
			const overlap = type === "runs" ? 31 * 86400000 : 120000;
			const full = job.initial && (type === "issues" || type === "pulls");
			const high = cursor.water[type] ?? (job.initial ? job.max : 0);
			if (!full && time < high - overlap) {
				more = false;
				break;
			}
			if (type === "runs") workflow(ctx, job, row);
			else discussion(ctx, job, row);
		}
	}
	if (more) cursor.pending.push({ ...job, page: job.page + 1 });
	else if (type === "branches") cursor.heads = job.heads;
	else if (job.max)
		cursor.water[type] = Math.max(cursor.water[type] ?? 0, job.max);
}

async function step(ctx, job) {
	const { api, cursor, emit } = ctx;
	if (job.type === "compare") return compare(ctx, job);
	if (job.type === "tip") {
		const row = await api(`commits/${oid(job.after)}`);
		if (row.sha !== job.after) throw Error("分支头不匹配");
		commit(ctx, job, row, job.comparison ?? "created");
	} else if (job.type === "attempt") {
		const row = await api(
			`actions/runs/${positive(job.id)}/attempts/${positive(job.from)}`,
		);
		if (row.id !== job.id || row.run_attempt !== job.from || !row.conclusion)
			throw Error("工作流重跑记录不完整");
		emit(runEvent(row));
		if (job.from + 1 < job.until)
			cursor.pending.push({ ...job, from: job.from + 1 });
	} else if (job.type === "reviews" || Object.hasOwn(lists, job.type))
		await scan(ctx, job);
	else throw Error("未知轮询任务");
}

// 调用方将事件和游标一起持久化。任何 GET 或数据校验失败都抛出，原游标可直接重试。
export async function poll(cursor, api) {
	const initial = cursor === null;
	cursor = initial
		? {
				version: 1,
				open: {},
				heads: {},
				seen: {},
				runs: {},
				water: {},
				pending: [],
			}
		: structuredClone(cursor);
	if (cursor.version !== 1) throw Error("不支持的 GitHub 游标版本");
	const { pending } = cursor;
	const events = new Map();
	const scheduled = new Set(
		pending.filter((job) => job.type === "reviews").map((job) => job.number),
	);
	function reviews(number, initial, since) {
		if (scheduled.has(number)) return;
		scheduled.add(number);
		pending.push({
			type: "reviews",
			number,
			initial,
			page: 1,
			since: since ?? null,
		});
	}
	// 每个列表每轮至少取一页。续页和逐条查询按先后顺序轮转，超额留在 JSON 游标里。
	const fresh = Object.keys(lists).filter(
		(type) => !pending.some((job) => job.type === type),
	);
	pending.unshift(
		...fresh.map((type) => ({
			type,
			initial,
			page: 1,
			...(type === "branches" && { heads: {} }),
		})),
	);
	pending.sort(
		(a, b) =>
			Number(Object.hasOwn(lists, b.type)) -
			Number(Object.hasOwn(lists, a.type)),
	);
	for (const item of Object.values(cursor.open))
		if (item.kind === "pr") reviews(item.number, false);
	const ctx = {
		cursor,
		api,
		reviews,
		emit: (event) => events.set(event.id, event),
	};
	for (let i = 0; i < budget && pending.length; i++)
		await step(ctx, pending.shift());
	cursor.ready = !pending.some((job) => job.initial);
	return {
		cursor,
		events: [...events.values()].sort((a, b) => a.at.localeCompare(b.at)),
	};
}
