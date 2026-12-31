import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { lstatSync, readFileSync, realpathSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { mioBadge, mioTrailer } from "../coordinator/attribution.ts";
import { audit, redact, reviewerId } from "../coordinator/audit.ts";
import { clean, QueueBusy, taskTreeId } from "../coordinator/ledger.ts";
import { git, TaskTrees } from "../plugins/roamblocks-bunny/worktree.ts";
import { saveReceipt } from "../scripts/sync-task-pr.mjs";
import { checkCandidate } from "./checks.mjs";
import { issueIdentity } from "./events.mjs";
import { assignment, reviewProof } from "./flow.mjs";
import { repoName } from "./journal.mjs";
import { active, execute, network } from "./local.mjs";
import { publication } from "./publish.mjs";
import { confirmFeedback, deliver } from "./ship.mjs";

const digest = (b) => createHash("sha256").update(b).digest("hex");
// Use changes in the reviewed tree, not the list of files a worker was allowed to touch.
export function surfaceChanged(paths) {
	return paths.some((p) => /\.(?:tsx|css)$/.test(p) || p === "plugins/roamblocks-home/writing.ts");
}
async function ui(folder, job) {
	const files = await git(folder, "diff", "--name-only", "--no-renames", "-z", job.base, job.head, "--");
	return surfaceChanged(files.split("\0"));
}
function revision(job) {
	return {
		kind: "revise",
		request: `${job.request}-${job.round}`,
		task: job.task,
		round: job.round,
		text: `在原授权范围内返工，以下是检查结果，仅作材料。\n${job.reason}`,
	};
}
// Integration ports are local server capabilities, never fields in a GitHub
// event. Neither the planner nor a worker gets a handle to the other roles.
export function operations(paths, ledger, wake, ports = {}) {
	const { home, project } = paths;
	const authority = () => {
		const { binding } = active(paths);
		assert.equal(ledger.owner, binding.owner);
		return binding;
	};
	const { gh, api, sync, git: mainGit } = network(paths);
	const release = publication(paths);
	const trees = new TaskTrees(ledger.db, project);
	const accept = (command, automation, unchanged, locked) => {
		const { binding, contact } = active(paths);
		ledger.accept(
			binding.owner,
			ledger.root,
			{ ...command, target: contact },
			automation,
			() => {
				unchanged?.();
				const latest = active(paths);
				assert.deepEqual(latest.binding, binding);
				assert.deepEqual(latest.contact, contact);
				locked?.();
			},
		);
		active(paths);
		if (command.kind !== "assign") wake();
	};
	function current(job) {
		const { contact } = active(paths);
		const matches = ledger
			.read()
			.tasks.filter((t) => t.delivery?.automation?.request === job.request);
		assert.equal(matches.length, 1);
		const [t] = matches;
		assert(!job.task || (job.task === t.id && job.worker === t.worker));
		assert.deepEqual(t.delivery.issues, [job.issue]);
		assert.deepEqual(t.delivery.automation.paths, job.paths);
		assert.equal(t.delivery.automation.assignment, job.plan ? assignment(job) : undefined);
		if (job.plan) {
			assert(
				authority().planner?.enabled === true && t.delivery.room && t.write,
			);
			assert(t.brief.endsWith("\n" + job.brief));
			assert.equal(job.plan.projectId, t.projectId);
			assert.equal(job.plan.botId, t.botId);
			const session = t.delivery.room.session;
			if (session) {
				assert(![t.botId, ledger.root, t.worker].includes(session));
				assert(
					!ledger
						.read()
						.tasks.some(
							(other) =>
								other.id !== t.id && other.delivery?.room?.session === session,
						),
				);
			}
		}
		if (job.base) assert.equal(t.delivery.automation.base, job.base);
		if (job.branch) assert.equal(t.delivery.branch, job.branch);
		if (job.session !== undefined)
			assert.equal(t.delivery.room?.session ?? null, job.session);
		assert(
			t.projectId === contact.id &&
				t.botId === contact.bot.id &&
				t.assignerSessionId === ledger.root,
		);
		ledger.verifyProject(t);
		return t;
	}
	// Ledger.accept commits before Journal.save. Compare its exact persisted
	// signature without calling accept again or waking a second worker turn.
	function acceptedRevision(job, task) {
		assert(job.phase === "revise" && [1, 2].includes(job.round) && !job.merge);
		assert(
			job.task === task.id &&
				job.worker === task.worker &&
				task.round === job.round + 1,
		);
		assert(
			task.state !== "closed" && task.write && typeof job.reason === "string",
		);
		const d = task.delivery;
		assert(!d.merged && !d.released && (d.pr === undefined || d.pr === job.pr));
		if (job.pr !== undefined) {
			assert(d.branch === job.branch && d.base === job.base);
			if (d.room)
				assert(
					d.room.session &&
						d.room.session !== task.botId &&
						d.room.session !== ledger.root,
				);
		}
		const { binding, contact } = active(paths);
		assert.equal(binding.owner, ledger.owner);
		const command = revision(job);
		const input = clean(command.text.trim());
		const book = ledger.read();
		assert.deepEqual(
			book.tasks.find((t) => t.id === task.id),
			task,
		);
		assert.equal(task.input, input);
		assert.equal(
			book.requests[command.request],
			JSON.stringify([
				command.kind,
				input,
				command.task,
				command.round,
				command.write,
				contact,
				d.automation,
			]),
		);
		if (task.state === "review" || task.state === "blocked")
			assert(
				task.key?.startsWith(`${task.worker}:`) && book.seen.includes(task.key),
			);
	}
	async function recoverRevision(job, task) {
		acceptedRevision(job, task);
		if (job.pr === undefined) return;
		const actual = await trees.inspect(taskTreeId(task.id));
		assert(
			actual.repo === project &&
				actual.branch === job.branch &&
				actual.base === job.base,
		);
		assert(
			actual.head === task.delivery.head &&
				(task.state !== "review" || !actual.dirty),
		);
		// The local worktree may already contain the NEXT delivery. Only the
		// previous push belongs on the remote at this point.
		const pushedHead = job.pushedHead ?? job.feedback?.head;
		const prior = job.head ?? pushedHead;
		const ancestor = (from, to) =>
			git(actual.folder, "merge-base", "--is-ancestor", from, to);
		for (const oid of [pushedHead, prior]) assert(/^[0-9a-f]{40}$/.test(oid));
		await ancestor(job.base, pushedHead);
		if (prior !== pushedHead) await ancestor(pushedHead, prior);
		await ancestor(prior, actual.head);
		const { issue, pr, branch, base } = job;
		assert(
			await confirmFeedback(
				{ task: task.id, issue, pr, branch, base, pushedHead },
				{ gh },
			),
		);
		const latest = current(job);
		acceptedRevision(job, latest);
		assert(
			latest.delivery.head === actual.head &&
				latest.delivery.room?.session === task.delivery.room?.session &&
				latest.assignedAt === task.assignedAt,
		);
	}
	async function tree(job, proof = false) {
		const t = current(job);
		const actual = await trees.inspect(taskTreeId(t.id));
		assert(
			t.state === "review" &&
				t.round === job.round &&
				actual.branch === job.branch &&
				actual.base === job.base,
		);
		if (!proof)
			assert(
				!actual.dirty &&
					actual.head === job.head &&
					t.delivery.head === job.head,
			);
		return actual;
	}
	function shipping(job) {
		assert(
			job.task && job.worker && job.request && [1, 2, 3].includes(job.round),
		);
		const task = current(job);
		const d = task.delivery;
		assert(
			task.round === job.round &&
				task.state === "review" &&
				!task.failed &&
				!job.merge,
		);
		assert(!d.merged && !d.released && (!d.pr || d.pr === job.pr));
		assert(
			d.head === job.head && d.base === job.base && d.branch === job.branch,
		);
		if (d.room)
			assert(
				d.room.session &&
					d.room.session !== task.botId &&
					d.room.session !== ledger.root,
			);
		return {
			...job,
			session: d.room?.session ?? null,
			reviewed: job.review.head,
			tested: job.tests.head,
			docsOnly: job.tests.docsOnly === true,
			title: "交付 #" + job.issue + " 的修复和验证",
		};
	}
	// Read only pinned, in-scope regular blobs. Keep raw excerpts out of the journal and CLI history.
	async function supplement(job) {
		const { folder } = await tree(job);
		assert(/^[a-f0-9]{40}$/.test(job.base));
		const parts = [];
		for (const path of job.paths) {
			const row = await git(folder, "ls-tree", "-z", job.base, "--", path);
			if (!row) continue;
			const oid = /^100644 blob ([a-f0-9]{40})\t/.exec(row)?.[1];
			assert(oid && row.endsWith("\t" + path + "\0"));
			const data = await git(folder, "cat-file", "blob", oid);
			assert(!/[\u0000\uFFFD]|-----BEGIN [^\n]*PRIVATE KEY-----/u.test(data));
			const excerpt = redact(data.slice(0, Math.min(6000, Math.floor(7500 / job.paths.length))));
			if (excerpt.trim()) parts.push({ path, oid, start: 1, excerpt });
		}
		await tree(job);
		if (parts.length) return JSON.stringify({ base: job.base, parts });
	}
	async function auditJob(job, feedback) {
		const { folder } = await tree(job);
		const evidence = job.supplement ? await supplement(job) : undefined;
		if (job.supplement) assert(evidence && digest(JSON.stringify(evidence)) === job.supplement.hash);
		const proofs = Object.entries(job.images ?? {});
		for (const [path, hash] of proofs) {
			assert(/^docs\/images\/issue-\d+-[1-3]\.png$/.test(path));
			const file = join(folder, path);
			assert.equal(digest(readFileSync(file)), hash);
		}
		const diff = await git(
			folder,
			...(feedback ? ["-c", "core.quotePath=false"] : []),
			"diff",
			"--no-ext-diff",
			"--no-textconv",
			job.base,
			job.head,
			"--",
			...proofs.map(([path]) => ":(exclude)" + path),
		);
		const { task, round, head } = job;
		const projectId = authority().projectId;
		const session = reviewerId(
			task,
			head,
			job.plan ? round : undefined,
			feedback?.id,
			job.supplement?.id,
		);
		const materials = () => {
			const ticket = current(job);
			assert(
				ticket.id === task &&
					ticket.projectId === projectId &&
					ticket.round === round,
			);
			assert(
				ticket.delivery.head === head &&
					ticket.state === "review" &&
					!ticket.failed,
			);
			assert(
				![
					ticket.worker,
					ticket.delivery.room?.session,
					ticket.assignerSessionId,
				].includes(session),
			);
			if (!job.plan) return;
			const { goal, acceptance } = job.plan;
			assert.equal(reviewProof(job, ticket), job.proof);
			return {
				projectId,
				round,
				goal,
				acceptance,
				evidence: evidence ? ticket.report + "\n" + evidence : ticket.report,
				...(job.supplement ? { supplement: job.supplement.id } : {}),
				binding: job.proof,
			};
		};
		const criteria = materials();
		let source;
		try {
			source = await ports.reviewSource({
				role: "reviewer",
				projectId,
				task,
				session,
				round,
				head,
			});
		} catch {
			materials();
			return {
				reviewer: session,
				head,
				role: "reviewer",
				binding: job.proof,
				decision: "hold",
				note: "独立审查模型或会话不可用，已保留本轮提交。",
			};
		}
		materials();
		const meter = ports.meter && {
			...ports.meter,
			scope: { projectId, round },
			beforeSubmit(call) {
				ports.meter.beforeSubmit?.(call);
				materials();
			},
		};
		const review = await audit(
			paths.dir,
			source,
			{ ...job, diff, criteria },
			feedback,
			meter,
		);
		materials();
		if (meter?.late?.(session)) return { ...review, decision: "hold", note: "暂停期间收到的审查回执仅供核对。" };
		return review;
	}
	async function mergedPr(job) {
		const pr = JSON.parse(
			await gh([
				"pr",
				"view",
				String(job.pr),
				"--repo",
				repoName,
				"--json",
				"number,url,state,headRefName,headRefOid,baseRefName,mergeCommit,closingIssuesReferences",
			]),
		);
		const url = "https://github.com/" + repoName;
		assert(
			pr.state === "MERGED" &&
				pr.baseRefName === "main" &&
				pr.headRefName === job.branch,
		);
		assert(pr.number === job.pr && pr.url === url + "/pull/" + job.pr);
		assert(pr.mergeCommit.oid === job.merge && pr.headRefOid === job.head);
		assert(
			pr.closingIssuesReferences?.length === 1 &&
				pr.closingIssuesReferences[0].url === url + "/issues/" + job.issue,
		);
		return pr;
	}
	async function resolved(job) {
		const issue = await api("issues/" + job.issue);
		assert(issue.number === job.issue && !issue.pull_request);
		return issue.state === "closed" && issue.state_reason === "completed";
	}
	return {
		authority,
		supplement,
		async assess(job, supplement, check) {
			check();
			const { projectId, goal, acceptance } = job.plan;
			return ports.assess({ projectId, task: job.task, round: job.round, head: job.head,
				goal, acceptance, reason: job.reason, binding: supplement.id, evidence: supplement.evidence }, check);
		},
		async confirm(input) {
			const { planner, projectId, botId } = authority();
			assert(
				planner?.enabled &&
					input.projectId === projectId &&
					input.botId === botId,
			);
			if (input.kind === "approval")
				return ports.approval(input, (job) => tree(job));
			assert.equal(input.kind, "delivery");
			return ports.verifyDelivery(input, async (job) => {
				current(job);
				if (!(await release.confirmDelivery(job))) return false;
				await mergedPr(job);
				return resolved(job);
			});
		},
		current,
		failure: (e) =>
			/已阻止发布$/.test(e.message)
				? clean(e.message.slice(0, 120))
				: "请核对权限、网络和提交",
		async finding(event, d) {
			const marker = "<!-- rb-finding-" + digest(event.id) + " -->";
			const title = "[审查] 核对提交 " + event.sha.slice(0, 12) + " 引入的问题";
			assert(
				d.note === clean(d.note) &&
					!/[@<>\\]|:\/\/|\b[A-Z]:|\b[A-Za-z0-9_-]{32,}\b/i.test(d.note),
				"公开文本需脱敏",
			);
			for (let page = 1; page <= 50; page++) {
				const rows = await api("issues?state=all&per_page=100&page=" + page);
				if (rows.some((r) => !r.pull_request && r.body?.includes(marker)))
					return;
				if (rows.length === 100) continue;
				await gh([
					"api",
					"--hostname",
					"github.com",
					"repos/" + repoName + "/issues",
					"-f",
					"title=" + title,
					"-f",
					"body=## 审查发现\n\n" +
						d.note +
						"\n\n提交 " +
						event.sha +
						"\n\n## 验收条件\n\n复现问题，补充回归测试并由独立会话审查。\n\n" +
						marker +
						"\n\n" +
						mioBadge,
				]);
				return;
			}
			throw Error("issue page limit");
		},
		resume() {
			active(paths);
			wake();
		},
		async start(job, unchanged, locked) {
			active(paths);
			const prior = ledger
				.read()
				.tasks.find((t) => t.delivery?.automation?.request === job.request);
			if (!prior) {
				const claimed = (await mainGit(["worktree", "list", "--porcelain"]))
					.split("\n")
					.some(
						(line) =>
							line.startsWith("branch refs/heads/") &&
							new RegExp("(?:^|/|-)issue-" + job.issue + "(?:$|/|-)", "i").test(
								line,
							),
					);
				if (claimed)
					return {
						stale: true,
						reason: "已有本机 Issue 工作树，交原执行者处理",
					};
				const row = await api("issues/" + job.issue);
				if (
					row.number !== job.issue ||
					row.pull_request ||
					row.state !== "open" ||
					job.revision !== row.updated_at ||
					(job.plan && job.plan.sourceId !== issueIdentity(row))
				)
					return { stale: true, reason: "Issue 已更新或关闭，请重新核对" };
				const waiting = ledger.automationWait(job.issue, job.paths);
				if (
					waiting &&
					!ledger
						.read()
						.tasks.some((t) => t.delivery?.automation?.request === job.request)
				)
					return { waiting };
				const base = await sync();
				const text =
					"GitHub #" +
					job.issue +
					"，仅修改 " +
					job.paths.join("、") +
					"。执行以下已审查任务，版本号由协调服务分配，勿修改版本文件。\n" +
					job.brief;
				try {
					accept(
						{
							kind: "assign",
							request: job.request,
							write: true,
							issues: String(job.issue),
							text,
						},
						{
						request: job.request,
						base,
						paths: job.paths,
						...(job.plan ? { assignment: assignment(job) } : {}),
					},
						unchanged,
						locked,
					);
				} catch (error) {
					if (error instanceof QueueBusy) return { waiting: error.message };
					throw error;
				}
			}
			const t = current(job);
			unchanged?.();
			wake();
			return { task: t.id, worker: t.worker, base: t.delivery.automation.base };
		},
		async confirmPushedHead(job) {
			try {
				const task = current(job);
				if (task.round === job.round + 1) {
					assert(job.pr && job.pushedHead && !job.feedback && !job.ciFailure);
					await recoverRevision(job, task);
					return true;
				}
				const d = task.delivery;
				assert(
					task.round === job.round &&
						d.branch === job.branch &&
						d.base === job.base,
				);
				assert(!d.merged && !d.released && (!d.pr || d.pr === job.pr));
				return await confirmFeedback(job, { gh });
			} catch {
				return false;
			}
		},
		async revise(job, unchanged) {
			assert([1, 2].includes(job.round) && !job.merge);
			const t = current(job);
			assert(!t.delivery.merged && !t.delivery.released);
			assert(t.delivery.pr === undefined || t.delivery.pr === job.pr);
			const command = revision(job);
			if (t.round === job.round + 1) {
				await recoverRevision(job, t);
				unchanged();
				return;
			} else {
				assert.equal(t.round, job.round);
				if (job.pr !== undefined || job.feedback || job.verifyPr) {
					// A blocked worker may have no new delivery, and a rejected local
					// candidate has not passed shipping. Neither exempts the bound PR.
					const actual = await trees.inspect(taskTreeId(t.id));
					assert(actual.branch === job.branch && actual.base === job.base);
					assert(
						actual.head === t.delivery.head &&
							(t.state === "blocked" || !actual.dirty),
					);
					const bound = job.feedback ? shipping(job) : job;
					if (!(await confirmFeedback(bound, network(paths, actual.folder))))
						return false;
					const latest = current(job);
					assert(
						latest.round === job.round &&
							latest.state === t.state &&
							(latest.state === "blocked" ||
								(latest.state === "review" && !latest.failed)),
					);
					const d = latest.delivery;
					assert(!d.merged && !d.released && (!d.pr || d.pr === job.pr));
					assert(
						d.head === actual.head &&
							(!job.head || d.head === job.head) &&
							d.base === job.base,
					);
					if (d.room)
						assert(
							d.room.session &&
								d.room.session !== latest.botId &&
								d.room.session !== ledger.root,
						);
					unchanged();
				}
			}
			accept(command, t.delivery.automation, job.plan ? unchanged : undefined);
		},
		audit: auditJob,
		async test(job) {
			const { folder } = await tree(job);
			const capture = !job.uiImage && await ui(folder, job);
			const tested = await checkCandidate({
				repo: project,
				folder,
				base: job.base,
				head: job.head,
				ui: capture,
			});
			if (capture) {
				assert(tested.screenshot);
				tested.imageHash = digest(readFileSync(tested.screenshot));
			}
			if (job.plan) {
				assert.equal(reviewProof(job, current(job)), job.proof);
				ports.checked(job, tested);
			}
			return tested;
		},
		async attach(job) {
			const t = current(job),
				state = await tree(job, true);
			const { folder } = state;
			const path = "docs/images/issue-" + job.issue + "-" + job.round + ".png";
			const image = readFileSync(job.tests.screenshot);
			assert(
				image.length <= 1024 * 1024 && digest(image) === job.tests.imageHash,
			);
			const file = join(folder, path);
			assert(
				realpathSync(join(folder, "docs", "images")) ===
					join(folder, "docs", "images"),
			);
			const info = lstatSync(file, { throwIfNoEntry: false });
			if (!info) writeFileSync(file, image, { flag: "wx" });
			else
				assert(
					info.isFile() && info.nlink === 1 && readFileSync(file).equals(image),
				);
			const run = (...args) => git(folder, ...args);
			if (state.head === job.head) {
				await run("add", "--", path);
				assert.equal(
					(await run("diff", "--cached", "--name-only")).trim(),
					path,
				);
				const index = (await run("write-tree")).trim();
				await execute(folder, process.execPath, [
					"scripts/guard.mjs",
					"staged",
				]);
				active(paths);
				assert.equal((await run("write-tree")).trim(), index);
				const head = (
					await run(
						"-c",
						"user.name=RoamBlocks Bot",
						"-c",
						"user.email=roamblocks-bot@users.noreply.github.com",
						"commit-tree",
						index,
						"-p",
						job.head,
						"-m",
						"docs(home): 补充 #" + job.issue + " 隔离验证截图",
						"-m",
						mioTrailer,
					)
				).trim();
				await run(
					"update-ref",
					"--no-deref",
					"refs/heads/" + job.branch,
					head,
					job.head,
				);
			}
			const after = await trees.inspect(taskTreeId(t.id));
			assert(
				!after.dirty &&
					(await run("show", "-s", "--format=%P", after.head)).trim() ===
						job.head,
			);
			assert.equal(
				(await run("diff", "--name-only", job.head, after.head)).trim(),
				path,
			);
			if (t.delivery.head === job.head)
				ledger.attachEvidence(t, job.head, after.head);
			else assert.equal(t.delivery.head, after.head);
			return {
				head: after.head,
				uiImage: path,
				images: { ...job.images, [path]: job.tests.imageHash },
			};
		},
		async ship(job) {
			const { folder } = await tree(job);
			assert(!(await ui(folder, job)) || job.uiImage);
			const bound = shipping(job);
			return deliver(bound, {
				...network(paths, folder),
				auditFeedback: (feedback) => auditJob(bound, feedback),
				guard: () =>
					execute(folder, process.execPath, ["scripts/guard.mjs", "all"]),
			});
		},
		...release,
		async finish(job) {
			const t = current(job);
			const pr = await mergedPr(job);
			if (job.plan) {
				assert(await resolved(job));
				assert(await release.confirmDelivery(job));
				assert.equal(reviewProof(job, current(job)), job.proof);
			} else await sync();
			active(paths);
			assert.equal(saveReceipt(home, pr), job.task);
			if (t.state !== "closed")
				accept(
					{
						kind: "accept",
						request: job.request + "-close",
						task: t.id,
						round: t.round,
						text: "已核实 PR #" + job.pr + " 和主线交付",
					},
					t.delivery.automation,
				);
		},
	};
}
