import { createHash } from "node:crypto";
import { mioBadge } from "../coordinator/attribution.ts";
import { docsOnly } from "./checks.mjs";

// All I/O belongs to the local operator. Neither the task agent nor this module gets credentials.
const repo = "lmy414/RoamBlocks";
const web = `https://github.com/${repo}`;
const remote = `${web}.git`;
const main = "refs/remotes/origin/main";
const required = [
	{ path: ".github/workflows/ci.yml", name: "CI", jobs: ["门禁：密钥与禁入路径", "插件：类型、格式、测试"] },
	{ path: ".github/workflows/issue-link.yml", name: "PR policy", jobs: ["issue-link"] },
];
const sha = (s) => typeof s === "string" && /^[a-f0-9]{40}$/.test(s) && !/^0+$/.test(s);
const number = (n) => Number.isSafeInteger(n) && n > 0 && n <= 2147483647;
const branchName = /^bunny\/[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$/;
const imageName = /^docs\/images\/(?:[\p{L}\p{N}_-]+\/)*[\p{L}\p{N}_-]+\.png$/u;

class Stop extends Error {
	constructor(message, state = "blocked") {
		super(message);
		this.state = state;
	}
}
function check(ok, reason, state) {
	if (!ok) throw new Stop(reason, state);
}
class CiFailure extends Stop {
	constructor(reason, source) {
		super(reason, "failed");
		this.source = source;
	}
}
function validateTarget({ branch, issue, base, pr }, head) {
	check(number(issue) && (pr === undefined || number(pr)), "Issue 或 PR 编号无效");
	check(typeof branch === "string" && branchName.test(branch), "需要已登记的任务分支");
	check(sha(base) && sha(head) && head !== base, "任务提交无效");
}
function validate(job) {
	const { head, reviewed, tested, title, uiImage } = job;
	validateTarget(job, head);
	check(reviewed === head && tested === head, "独立审查和本机隔离检查必须覆盖当前提交");
	check(typeof title === "string" && title.trim() && title.length <= 256 && !/\p{C}/u.test(title), "公开标题无效");
	check(uiImage === undefined || (typeof uiImage === "string" && imageName.test(uiImage)), "截图路径无效");
}

async function local(job, git) {
	check((await git(["symbolic-ref", "HEAD"])).trim() === `refs/heads/${job.branch}`, "工作树分支已变化");
	check((await git(["rev-parse", "--verify", "HEAD^{commit}"])).trim() === job.head, "任务 HEAD 已变化");
	check((await git(["merge-base", job.base, job.head])).trim() === job.base, "任务没有基于登记的主线提交");
	if (job.docsOnly) {
		check(await docsOnly((...args) => git(args), job.base, job.head), "纯文档检查回执与当前改动不符");
	}
	const status = await git([
		"status",
		"--porcelain=v1",
		"-z",
		"--untracked-files=all",
		"--ignored=matching",
		"--ignore-submodules=none",
	]);
	check(status === "", "工作树或索引不干净");
	const files = await git(["ls-files", "-v", "-z"]);
	check(
		files.length > 0 && files.split("\0").every((file) => !file || file.startsWith("H ")),
		"索引含隐藏或未合并的文件",
	);
	if (job.uiImage) {
		const entry = await git(["ls-tree", "-z", job.head, "--", job.uiImage]);
		check(
			/^100644 blob [a-f0-9]{40}\t/.test(entry) && entry.split("\t")[1] === `${job.uiImage}\0`,
			"截图未随本次审查的提交入库",
		);
	}
}

// Query by branch even when a number was saved. A lost POST response, a closed PR and a fork
// reusing the same branch must never be mistaken for permission to create a new PR.
const query = `query($issue:Int!, $branch:String!, $ref:String!) {
 repository(owner:"lmy414", name:"RoamBlocks") {
  nameWithOwner defaultBranchRef { name target { oid } }
  issue(number:$issue) { url state }
  ref(qualifiedName:$ref) { target { oid } }
  pullRequests(first:2, headRefName:$branch, states:[OPEN,CLOSED,MERGED]) {
   nodes {
    number url state title body createdAt lastEditedAt headRepository { nameWithOwner } headRefName headRefOid baseRefName baseRefOid
    mergeCommit { oid } isDraft mergeable mergeStateStatus reviewDecision
    closingIssuesReferences(first:100) { pageInfo { hasNextPage } nodes { url } }
    reviewThreads(first:100) { pageInfo { hasNextPage } nodes {
     isResolved isOutdated comments(first:20) { pageInfo { hasNextPage } nodes {
      id state path body commit { oid } originalCommit { oid } pullRequestReview { state }
     } }
    } }
    latestOpinionatedReviews(first:100) { pageInfo { hasNextPage } nodes { id state body commit { oid } } }
    reviews(first:100, states:[COMMENTED]) { pageInfo { hasNextPage } nodes { id state body commit { oid } } }
    commits(last:1) { nodes { commit { oid statusCheckRollup {
     state contexts(first:100) { pageInfo { hasNextPage } nodes {
      __typename
      ... on CheckRun { name status conclusion checkSuite { id app { slug } } }
      ... on StatusContext { state }
     } }
    } } } }
   }
  }
 }
}`;
async function read(job, api) {
	const result = await api(
		"graphql",
		"-f",
		`query=${query}`,
		"-F",
		`issue=${job.issue}`,
		"-f",
		`branch=${job.branch}`,
		"-f",
		`ref=refs/heads/${job.branch}`,
	);
	const r = result.data?.repository;
	check(
		!result.errors && r?.nameWithOwner === repo && r.defaultBranchRef?.name === "main",
		"无法核实 GitHub 仓库和默认分支",
	);
	const issue = `${web}/issues/${job.issue}`;
	check(r.issue?.url === issue, "找不到本仓库 Issue");
	const list = r.pullRequests?.nodes;
	check(Array.isArray(list) && list.length <= 1 && (!list.length || list[0]), "同名分支对应的 PR 不唯一");
	const [pr] = list;
	check(!job.pr || pr?.number === job.pr, "登记的 PR 与任务分支不符");
	if (pr) {
		check(
			number(pr.number) &&
				pr.url === `${web}/pull/${pr.number}` &&
				pr.headRepository?.nameWithOwner === repo &&
				pr.headRefName === job.branch &&
				pr.baseRefName === "main" &&
				sha(pr.headRefOid),
			"PR 来源、目标或提交不符",
		);
		const links = job.task ? complete(pr.closingIssuesReferences) : pr.closingIssuesReferences?.nodes;
		check(
			pr.body?.split(/\r?\n/).includes(`Closes #${job.issue}`) &&
				(!job.task || links.length === 1) &&
				links?.some((item) => item?.url === issue),
			"PR 未实际关联本仓库指定 Issue",
		);
		if (pr.state === "MERGED") {
			check(pr.headRefOid === job.head && sha(pr.mergeCommit?.oid), "已合并 PR 与任务提交不符");
			return { pr };
		}
		check(pr.state === "OPEN" && pr.baseRefOid === job.base, "PR 已关闭或基线变化");
	}
	check(
		r.issue.state === "OPEN" && r.defaultBranchRef.target?.oid === job.base,
		"Issue 已关闭或 main 已前进，需要重新核对",
	);
	const tip = r.ref === null ? null : r.ref?.target?.oid;
	check((tip === null || sha(tip)) && (!pr || pr.headRefOid === tip), "远端分支与 PR 提交不一致");
	check(tip === null || tip === job.head || (job.pr && pr), "同名远端分支已有其他提交");
	return { pr, tip };
}

function complete(connection) {
	check(
		connection?.pageInfo?.hasNextPage === false && Array.isArray(connection.nodes),
		"GitHub 返回的审查或检查记录不完整",
	);
	return connection.nodes;
}
// The listener also observes unrelated tickets and comments with no commit. Only the
// live, fully bound PR can supply material. Never infer a head from poll time or text.
function snapshot(job, pr) {
	check(
		["OPEN", "MERGED"].includes(pr.state) &&
			pr.isDraft === false &&
			job.pr === pr.number &&
			pr.headRefOid === job.head &&
			pr.commits?.nodes?.[0]?.commit?.oid === job.head &&
			typeof pr.title === "string",
		"PR 审查来源或最新提交不符",
	);
	const { request, task, worker, session, issue, branch, base, head, round } = job;
	const binding = { request, task, worker, session, issue, pr: job.pr, branch, base, head, round };
	const items = [];
	function add(kind, row) {
		check(typeof row.id === "string" && row.id && typeof row.body === "string", "PR 审查材料不完整");
		items.push({ kind, id: row.id, path: row.path, body: row.body });
	}
	for (const review of complete(pr.latestOpinionatedReviews)) {
		if (review.state === "CHANGES_REQUESTED" && review.commit?.oid === head) add(review.state, review);
	}
	for (const review of complete(pr.reviews)) {
		if (review.state === "COMMENTED" && review.commit?.oid === head && review.body?.trim()) add(review.state, review);
	}
	for (const thread of complete(pr.reviewThreads)) {
		if (thread.isResolved || thread.isOutdated) continue;
		check(thread.isResolved === false && thread.isOutdated === false, "无法核实审查讨论状态");
		for (const comment of complete(thread.comments)) {
			if (
				comment.state === "SUBMITTED" &&
				comment.commit?.oid === head &&
				comment.originalCommit?.oid === head &&
				["CHANGES_REQUESTED", "COMMENTED", "APPROVED"].includes(comment.pullRequestReview?.state)
			)
				add("INLINE", comment);
		}
	}
	items.sort((a, b) => a.id.localeCompare(b.id));
	const id = createHash("sha256")
		.update(JSON.stringify([binding, pr.title, pr.body, items]))
		.digest("hex");
	const material = [pr.title, pr.body, ...items.map((row) => `${row.kind} ${row.path ?? ""}\n${row.body}`)].join("\n");
	return { binding, id, material, count: items.length };
}

function passed(job, { binding, id, count }) {
	const receipt = job.feedback;
	return (
		receipt?.id === id &&
		receipt.count === count &&
		receipt.decision === "pass" &&
		receipt.reviewer === `pr-${id}` &&
		receipt.reviewer !== job.worker &&
		receipt.reviewer !== job.session &&
		Object.entries(binding).every(([key, value]) => receipt[key] === value)
	);
}

async function auditPull(job, pr, ops) {
	if (!job.task) return; // Standalone gate checks have no worker or feedback route.
	const current = snapshot(job, pr);
	if (passed(job, current)) return;
	const { binding, id, material, count } = current;
	const review = await ops.auditFeedback({ id, pr: job.pr, round: job.round, material });
	check(
		review.head === job.head && review.reviewer === `pr-${id}` && review.reviewer !== job.worker,
		"PR 独立审查回执不符",
	);
	// PR text alone has no commit association. A finding without a current review
	// or inline comment needs local confirmation and must not consume another round.
	const decision = !count && review.decision === "revise" ? "hold" : review.decision;
	return {
		state: "feedback",
		pr: job.pr,
		feedback: { ...binding, id, count, reviewer: review.reviewer, decision, note: review.note },
	};
}

// Re-read immediately before returning a task. An edited/dismissed review or a
// competing merge invalidates the pending delivery, even after a monitor restart.
export async function confirmFeedback(job, ops) {
	// A later local round may have a different (or no) candidate. Its only
	// remote authority is the last confirmed push, never the last rejected SHA.
	const pushed = job.pushedHead ?? job.feedback?.head;
	check(job.task && number(job.pr), "缺少任务 PR 登记");
	validateTarget(job, pushed);
	if (job.feedback) {
		validate(job);
		check(job.head === pushed, "反馈与最近推送的提交不符");
		await local(job, (args) => ops.git(args));
	}
	const api = async (...args) => JSON.parse(await ops.gh(["api", "--hostname", "github.com", ...args]));
	const { pr, tip } = await read(job, api);
	if (tip !== pushed || pr?.state !== "OPEN" || pr.isDraft !== false || pr.commits?.nodes?.[0]?.commit?.oid !== pushed)
		return false;
	if (!job.feedback) return !job.ciFailure;
	const current = snapshot(job, pr);
	if (current.id !== job.feedback.id) return false;
	if (!job.ciFailure) return true;
	check(passed(job, current), "CI 返工缺少独立审查通过记录");
	// Read-only recheck. The rollup can lag a rerun, so also verify the latest
	// real workflow runs before spending a round. Never enter the merge path.
	if (!canRetryCi(job, pr)) return false;
	try {
		await suites(job, api, pr);
		return false;
	} catch (error) {
		if (error instanceof Stop && error.state === "waiting") return false;
		if (!(error instanceof CiFailure)) throw error;
	}
	// Fetching Actions is another network round trip. Recheck the PR after it.
	const latest = await read(job, api);
	return (
		latest.tip === pushed &&
		latest.pr?.state === "OPEN" &&
		passed(job, snapshot(job, latest.pr)) &&
		canRetryCi(job, latest.pr)
	);
}

function canRetryCi(job, pr) {
	try {
		ready(job, pr);
		// A workflow failure can be visible in Actions before it appears in the rollup.
		return job.ciFailure === "workflow";
	} catch (error) {
		if (error instanceof CiFailure) return true;
		if (error instanceof Stop && error.state === "waiting") return false;
		throw error;
	}
}

function ready(job, pr) {
	check(pr.isDraft === false, "PR 仍是草稿");
	check(
		complete(pr.reviewThreads).every((thread) => thread?.isResolved === true),
		"仍有未解决的审查讨论",
		job.task && pr.state === "OPEN" ? "waiting" : "failed",
	);
	check(
		pr.reviewDecision !== "CHANGES_REQUESTED" &&
			complete(pr.latestOpinionatedReviews).every((review) => ["APPROVED", "DISMISSED"].includes(review?.state)),
		"仍有审查要求修改",
		job.task && pr.state === "OPEN" ? "waiting" : "failed",
	);
	check(pr.reviewDecision === null || pr.reviewDecision === "APPROVED", "等待 GitHub 要求的审查", "waiting");
	check(!job.uiImage || screenshotLine(pr.body) === image(job), "PR 缺少当前提交的已审核截图");
	const commit = pr.commits?.nodes?.[0]?.commit;
	check(commit?.oid === job.head && pr.headRefOid === job.head, "PR 最新提交与已审查提交不符");
	const checks = commit.statusCheckRollup;
	if (["ERROR", "FAILURE"].includes(checks?.state)) throw new CiFailure("GitHub 检查失败", "checks");
	check(checks?.state === "SUCCESS", "等待当前提交的检查", "waiting");
	const runs = complete(checks.contexts);
	for (const run of runs) {
		if (run?.__typename === "StatusContext") check(run.state === "SUCCESS", "提交状态尚未成功", "waiting");
		else {
			check(run?.__typename === "CheckRun" && run.status === "COMPLETED", "检查尚未完成", "waiting");
			if (run.conclusion !== "SUCCESS") throw new CiFailure("检查失败、跳过或取消", "checks");
		}
	}
	if (pr.state !== "MERGED") {
		check(pr.mergeable !== "CONFLICTING" && pr.mergeStateStatus !== "DIRTY", "PR 存在合并冲突");
		check(pr.mergeable === "MERGEABLE" && pr.mergeStateStatus === "CLEAN", "等待 GitHub 确认可以合并", "waiting");
	}
	return runs;
}

// Names alone are insufficient. Bind the checks to the latest runs of the two actual
// workflow files on this PR, excluding same-name jobs from other workflows and apps.
async function suites(job, api, pr) {
	const { total_count, workflow_runs } = await api(
		`repos/${repo}/actions/runs?event=pull_request&head_sha=${job.head}&per_page=100`,
	);
	check(Array.isArray(workflow_runs) && workflow_runs.length === total_count, "工作流记录不完整");
	const expected = new Map();
	const ids = new Set();
	let failed = false;
	for (const workflow of required) {
		// Pick the newest run before testing its PR association. A mismatched new run
		// must never make an older success eligible. GitHub can return pull_requests: [].
		const latest = workflow_runs
			.filter((r) => r.path === workflow.path && r.event === "pull_request" && r.head_sha === job.head)
			.sort((a, b) => b.run_number - a.run_number || (b.run_attempt ?? 1) - (a.run_attempt ?? 1))[0];
		check(
			latest?.name === workflow.name &&
				latest.head_branch === job.branch &&
				latest.head_repository?.full_name === repo &&
				Array.isArray(latest.pull_requests) &&
				(latest.pull_requests.length === 0 ||
					(latest.pull_requests.length === 1 && latest.pull_requests[0]?.number === pr.number)) &&
				Date.parse(latest.created_at) >= Date.parse(pr.createdAt),
			"等待与当前任务对应的工作流记录",
			"waiting",
		);
		const id = latest.check_suite_node_id;
		check(
			latest.status === "completed" &&
				typeof latest.conclusion === "string" &&
				latest.conclusion &&
				typeof id === "string" &&
				id &&
				!ids.has(id),
			"等待当前 PR 的 CI 和 issue-link",
			"waiting",
		);
		ids.add(id);
		if (pr.lastEditedAt && workflow.path === ".github/workflows/issue-link.yml") {
			check(Date.parse(latest.created_at) >= Date.parse(pr.lastEditedAt), "等待 PR 编辑后的 issue-link", "waiting");
		}
		if (latest.conclusion !== "success") {
			check(
				!job.task || latest.conclusion === "failure",
				"指定工作流未正常结束，请核对并重跑 CI 和 issue-link 后恢复门禁",
			);
			failed = true;
		}
		for (const name of workflow.jobs) expected.set(name, id);
	}
	if (failed) throw new CiFailure("当前 PR 的工作流未通过", "workflow");
	return expected;
}

const imagePrefix = `![改动后的界面](https://raw.githubusercontent.com/${repo}/`;
function image(job) {
	return `${imagePrefix}${job.head}/${encodeURI(job.uiImage)})`;
}
function screenshotLine(text) {
	const lines = text.split(/\r?\n/).filter((line) => line.startsWith("![改动后的界面]("));
	const [line] = lines;
	check(
		lines.length === 1 && line.startsWith(imagePrefix) && text.indexOf(line) === text.lastIndexOf(line),
		"无法唯一识别原截图链接",
	);
	const path = line.slice(imagePrefix.length, -1);
	const head = path.slice(0, 40);
	let uiImage;
	try {
		uiImage = decodeURI(path.slice(41));
	} catch {
		throw new Stop("原截图链接编码异常");
	}
	check(sha(head) && imageName.test(uiImage) && line === image({ head, uiImage }), "原截图链接不符合模板");
	return line;
}

// Replace a single generated line. Re-read immediately before PATCH to preserve concurrent edits.
async function updateImage(job, pr, git, api) {
	const old = screenshotLine(pr.body);
	const next = pr.body.replace(old, image(job));
	await local(job, git);
	const current = await read(job, api);
	check(current.tip === job.head && current.pr.body === pr.body, "PR 已变化，等待重新核对截图", "waiting");
	const result = await api(`repos/${repo}/pulls/${job.pr}`, "--method", "PATCH", "-f", `body=${next}`);
	check(
		result.number === job.pr && result.head?.sha === job.head && result.body === next,
		"截图更新回执不符",
		"waiting",
	);
	return { state: "waiting", pr: job.pr, reason: "已更新截图，等待 GitHub 重新检查" };
}
// Pre-#49 PRs have no badge footer. Keep this exact template for lost creation receipt recovery.
function template(job) {
	return `## 关联 Issue

Closes #${job.issue}

## 这次改了什么

${job.title}

## 验收怎么判

按 [Issue #${job.issue}](${web}/issues/${job.issue}) 的验收条件逐项复核。

## 实现依据与风险

任务基于 [main 的这一提交](${web}/commit/${job.base})。如需回退，另开 PR 撤销合并提交。
${job.uiImage ? `\n## 改动后的界面截图\n\n打开项目直聊，查看隔离测试中的模拟对话。\n\n${image(job)}\n` : ""}
## 测了什么

- [x] 当前提交已通过独立审查和本机隔离${job.docsOnly ? "检查（纯文档，免构建和测试）" : "测试"}
- [x] 已通过全量门禁 \`node scripts/guard.mjs all\`

## 没测到什么

本机结果不包含 GitHub Actions 和站长验收，合并前另查 GitHub 检查结果。

## 收尾

- [ ] 复核任务进展、体验记录和适用的决策记录`;
}
function body(job) {
	return `${template(job)}\n\n${mioBadge}`;
}

async function verify(job, pr, git, api, expected) {
	if (job.task) {
		check(job.pr === pr.number && passed(job, snapshot(job, pr)), "已合并 PR 缺少对应当前材料的独立审查通过记录");
	}
	const merge = pr.mergeCommit.oid;
	check(!expected || merge === expected, "GitHub 合并回执不一致");
	// A manual merge or a lost response is no evidence that the PR passed its gates.
	// A merged branch cannot be revised automatically. Hold it for operator review.
	try {
		verifySuites(ready(job, pr), await suites(job, api, pr));
	} catch (error) {
		if (error instanceof Stop && error.state === "failed") throw new Stop(`已合并 PR 需核对，${error.message}`);
		throw error;
	}
	await git(["fetch", "--no-tags", "--no-recurse-submodules", remote, `refs/heads/main:${main}`]);
	const parents = (await git(["show", "-s", "--format=%P", merge])).trim();
	check(parents === `${job.base} ${job.head}`, "合并双亲不符，主线或任务提交在合并时发生变化");
	check((await git(["merge-base", merge, main])).trim() === merge, "主线未包含该合并提交");
	return { state: "merged", pr: pr.number, merge };
}

async function pushOrOpen(job, pr, tip, git, api, guard) {
	if (tip && tip !== job.head) {
		check(
			(!job.task || job.pushedHead === tip) &&
				tip !== job.base &&
				(await git(["merge-base", job.base, tip])).trim() === job.base &&
				(await git(["merge-base", tip, job.head])).trim() === tip,
			"返工提交不能快进已绑定的 PR",
		);
	}
	try {
		await guard();
	} catch {
		throw new Stop("推送前全量门禁未通过", "failed");
	}
	await local(job, git);
	const current = await read(job, api);
	check(current.tip === tip && current.pr?.number === pr?.number, "扫描期间远端分支或 PR 已变化");
	if (tip !== job.head) {
		await git(["push", "--no-follow-tags", "--recurse-submodules=no", remote, `${job.head}:refs/heads/${job.branch}`]);
		return {
			state: "waiting",
			...(pr ? { pr: pr.number } : {}),
			...(job.task && pr ? { pushedHead: job.head } : {}),
			reason: "已推送任务分支，等待 GitHub 同步",
		};
	}
	const created = await api(
		`repos/${repo}/pulls`,
		"--method",
		"POST",
		"-f",
		`head=${job.branch}`,
		"-f",
		"base=main",
		"-f",
		`title=${job.title}`,
		"-f",
		`body=${body(job)}`,
	);
	check(
		number(created.number) &&
			created.html_url === `${web}/pull/${created.number}` &&
			created.head?.repo?.full_name === repo &&
			created.head.ref === job.branch &&
			created.head.sha === job.head &&
			created.base?.repo?.full_name === repo &&
			created.base.ref === "main" &&
			created.base.sha === job.base,
		"新建 PR 的回执与任务不符",
	);
	return { state: "opened", pr: created.number };
}

function verifySuites(checks, expected) {
	for (const [name, suite] of expected) {
		check(
			checks.some(
				(run) =>
					run.__typename === "CheckRun" &&
					run.name === name &&
					run.checkSuite?.id === suite &&
					run.checkSuite.app?.slug === "github-actions",
			),
			"等待指定工作流的全部检查",
			"waiting",
		);
	}
}

// A red rollup is not proof that either required workflow failed. Resolve the
// discrepancy here, before queuing a revision (including on the pre-merge read).
async function openChecks(job, pr, api) {
	try {
		return ready(job, pr);
	} catch (error) {
		if (!job.task || !(error instanceof CiFailure)) throw error;
		try {
			await suites(job, api, pr);
		} catch (workflow) {
			if (workflow instanceof CiFailure) throw error;
			throw workflow;
		}
		const latest = await read(job, api);
		check(
			latest.tip === job.head && latest.pr?.state === "OPEN" && passed(job, snapshot(job, latest.pr)),
			"PR 已变化，等待重新核对",
			"waiting",
		);
		try {
			ready(job, latest.pr);
		} catch (again) {
			if (!(again instanceof CiFailure)) throw again;
			throw new Stop(
				"CI 和 issue-link 已通过，仍有额外检查失败、取消或跳过。请在 PR 的 Checks 核对并重跑异常检查，全部通过后恢复门禁",
			);
		}
		throw new Stop("检查已更新，等待重新核对", "waiting");
	}
}

async function mergeWhenReady(job, pr, git, api, ops) {
	const feedback = await auditPull(job, pr, ops);
	if (feedback) return feedback;
	const checks = await openChecks(job, pr, api);
	const expected = await suites(job, api, pr);
	verifySuites(checks, expected);
	await local(job, git);
	const current = await read(job, api);
	if (current.pr.state === "MERGED") return await verify(job, current.pr, git, api);
	check(
		current.pr.body === pr.body && current.pr.lastEditedAt === pr.lastEditedAt,
		"PR 正文已变更，等待重新检查",
		"waiting",
	);
	const update = await auditPull(job, current.pr, ops);
	if (update) return update;
	verifySuites(await openChecks(job, current.pr, api), expected);
	const result = await api(
		`repos/${repo}/pulls/${job.pr}/merge`,
		"--method",
		"PUT",
		"-f",
		"merge_method=merge",
		"-f",
		`sha=${job.head}`,
	);
	check(result.merged === true && sha(result.sha), "GitHub 未确认合并");
	const after = await read(job, api);
	check(after.pr.state === "MERGED", "等待 GitHub 确认合并", "waiting");
	return await verify(job, after.pr, git, api, result.sha);
}

// One remote mutation per invocation. On interrupted writes recover from GitHub, never from
// the local phase alone. Only the operator-supplied guard runs the trusted full scanner.
export async function deliver(input, ops) {
	const job = { ...input };
	const git = (args) => ops.git(args);
	const api = async (...args) => JSON.parse(await ops.gh(["api", "--hostname", "github.com", ...args]));
	try {
		validate(job);
		await local(job, git);
		const { pr, tip } = await read(job, api);
		if (pr?.state === "MERGED") return await verify(job, pr, git, api);
		if (job.task && !job.pr && tip === job.head) {
			// Persist intent before POST. A matching branch and Closes line alone cannot
			// establish that an otherwise unknown PR is a lost creation receipt.
			if (!pr && job.opening !== job.head) return { state: "opening" };
			if (pr) {
				const text = pr.body.replaceAll("\r\n", "\n");
				check(
					job.opening === job.head &&
						pr.title === job.title &&
						(text === body(job) || text === template(job)),
					"无法确认未登记 PR 的创建记录",
				);
			}
		}
		if (pr && !job.pr) return { state: "opened", pr: pr.number };
		if (tip !== job.head || !pr) return await pushOrOpen(job, pr, tip, git, api, () => ops.guard());
		if (job.uiImage && screenshotLine(pr.body) !== image(job)) return await updateImage(job, pr, git, api);
		return await mergeWhenReady(job, pr, git, api, ops);
	} catch (error) {
		const saved = number(job.pr) ? { pr: job.pr } : {};
		if (job.task && error instanceof CiFailure) saved.ciFailure = error.source;
		if (error instanceof Stop) return { ...saved, state: error.state, reason: error.message };
		// Never expose command output, local paths, credentials or PR contents to the caller.
		return { ...saved, state: "waiting", reason: "Git 或 GitHub 操作未确认，重试时重新核实" };
	}
}
