import { existsSync, lstatSync, readFileSync, realpathSync } from "node:fs";
import { basename, isAbsolute, join } from "node:path";
import { isDeepStrictEqual } from "node:util";
import { forbidden } from "@earendil-works/pi-roam/v1";
import type { ServerRuntime } from "@earendil-works/pi-roam/v1/server";
import { readLedger } from "./channel-log.ts";
import type { ProjectScope } from "./contract.ts";
import { readBook } from "./directory.ts";
import { approved } from "./register.ts";
import { roomOperation } from "./task-rooms.ts";
import type { Assignment } from "./task-wire.ts";

type Visit = ProjectScope & { owner: string; task: string; round: number; session: string };

const uuid = /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/;

function identity(path: string) {
	if (!isAbsolute(path) || /^[/\\]{2}/.test(path) || realpathSync(path) !== path) throw Error();
	const stat = lstatSync(path, { bigint: true });
	if (!stat.isDirectory() || !stat.ino) throw Error();
	return [String(stat.dev), String(stat.ino)];
}

// Resolve the execution location exclusively from the registered checkout, never from a URL or the client.
// Same directory identity and worktree HEAD checks as coordinator/ledger.ts executing().
function assignment(data: string, { owner, root, projectId, botId, task, round, session }: Visit): Assignment {
	const home = join(data, "roamblocks");
	const repo = approved(data);
	const json = (name: string) => JSON.parse(readFileSync(join(home, name + ".json"), "utf8"));
	const { records } = readBook(json("contacts"), owner);
	const bot = records.find((r) => r.profile.id === botId);
	const receipt = join(home, "task-sessions", session + ".json");
	if (
		!uuid.test(session) ||
		!uuid.test(task) ||
		!Number.isSafeInteger(round) ||
		round < 1 ||
		realpathSync(receipt) !== receipt ||
		!bot?.profile.face ||
		bot.projects.size !== 1 ||
		![...bot.projects].some(([id, dir]) => id === projectId && dir === repo) ||
		records.some(({ profile }) => profile.id === session || profile.sessions.some((id) => id === session)) ||
		json("owner").owner !== owner ||
		(existsSync(join(home, "github-loop", "listener.json")) && json("github-loop/listener").session === session)
	)
		throw Error();
	return readLedger(join(home, "tasks.sqlite"), (db) => {
		const rows = db
			.prepare(`SELECT w.folder,w.identity,w.branch,w.base,s.worker,t.value->>'$.delivery.issues[0]' AS issue,
			json_type(t.value,'$.delivery.automation.request')='text' AS automated
			FROM book b,json_each(b.data,'$.tasks') t
			JOIN task_sessions s ON s.task=t.value->>'id' AND s.worker=t.value->>'worker'
			JOIN bunny_worktrees w ON w.id=json_array(NULL,NULL,s.task)
			WHERE b.id=1 AND b.data->>'owner'=? AND b.data->>'root'=? AND b.data->>'$.workspace.directory'=?
			AND t.value->>'assignerSessionId'=? AND t.value->>'projectId'=? AND t.value->>'$.target.id'=?
			AND t.value->>'botId'=? AND t.value->>'$.target.bot.id'=? AND s.task=? AND t.value->>'round'=?
			AND t.value->>'$.delivery.room.session'=? AND t.value->>'$.delivery.room.phase' IN ('active','resting')
			AND coalesce(t.value->>'$.delivery.released',0)=0 AND w.repo=? AND w.status='ready'
			AND w.branch=t.value->>'$.delivery.branch' AND w.base=t.value->>'$.delivery.base'`)
			.all(
				owner,
				root,
				JSON.stringify([repo, ...identity(repo)]),
				root,
				projectId,
				projectId,
				botId,
				botId,
				task,
				round,
				session,
				repo,
			);
		const row = rows[0];
		if (
			rows.length !== 1 ||
			typeof row.folder !== "string" ||
			typeof row.worker !== "string" ||
			typeof row.issue !== "number" ||
			typeof row.branch !== "string" ||
			!row.branch ||
			row.branch === "main" ||
			typeof row.base !== "string" ||
			!/^[a-f0-9]{40}$/.test(row.base) ||
			identity(row.folder).join(":") !== row.identity ||
			readFileSync(join(repo, ".git", "worktrees", basename(row.folder), "HEAD"), "utf8").trim() !==
				"ref: refs/heads/" + row.branch
		)
			throw Error();
		return {
			owner,
			task,
			round,
			session,
			project: projectId,
			bot: botId,
			worker: row.worker,
			folder: row.folder,
			issue: row.issue,
			automated: !!row.automated,
		};
	});
}

// Only checks the existing session through Pi read paths; it never creates, restores, unarchives or submits.
export async function verifyTaskView(runtime: ServerRuntime, visit: Visit, signal?: AbortSignal) {
	try {
		const job = assignment(runtime.dataDir, visit);
		const result = await roomOperation(runtime, { ...job, op: "view" }, signal ?? AbortSignal.timeout(10000));
		signal?.throwIfAborted();
		if (result.session !== visit.session || !isDeepStrictEqual(job, assignment(runtime.dataDir, visit)))
			throw Error();
		return true;
	} catch {
		throw forbidden("任务会话不可用，请核对项目和访问权限");
	}
}
