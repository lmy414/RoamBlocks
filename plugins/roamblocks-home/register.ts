import { randomUUID } from "node:crypto";
import { existsSync, readFileSync, realpathSync, renameSync, statSync, writeFileSync } from "node:fs";
import { basename, isAbsolute, join, resolve } from "node:path";
import { type Context, type PersonId, until, Workspace, type WorkspaceId } from "@earendil-works/pi-roam/v1";
import { Project } from "@earendil-works/pi-roam/v1/coding";
import { ThisDevice } from "@earendil-works/pi-roam/v1/environments";
import type { ModelChoice } from "@earendil-works/pi-roam/v1/harness";
import { SessionModels } from "@earendil-works/pi-roam/v1/providers";
import { makeWorkspace, OneThing, type ServerRuntime, Things } from "@earendil-works/pi-roam/v1/server";
import { nearestDefaults } from "@earendil-works/pi-roam/v1/server/sessions";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import { botNameKey } from "./contacts.ts";
import { readBook } from "./directory.ts";
import { resolveFromOffers } from "./roles.ts";

export function approved(data: string) {
	const dir = join(data, "roamblocks");
	const { project } = JSON.parse(readFileSync(join(dir, "config.json"), "utf8"));
	if (
		typeof project !== "string" ||
		!isAbsolute(project) ||
		/^[/\\]{2}/.test(project) ||
		realpathSync(project) !== resolve(project) ||
		!statSync(project).isDirectory() ||
		!basename(project)
	)
		throw Error("目录需要核对");
	return resolve(project);
}
type Registration = {
	request: string;
	name: string;
	note: string;
	face: string;
	projects: string[];
	folder: string;
};

// See docs/Bot与任务管理.md. An existing name alone never authorizes marking a private session.
export function registrationFor(records: ReturnType<typeof readBook>["records"], input: Registration) {
	const name = input.name.trim();
	const note = input.note.trim();
	const key = botNameKey(name);
	if (
		typeof input.request !== "string" ||
		!/^[a-z0-9-]{8,80}$/i.test(input.request) ||
		!key ||
		key === "bunny" ||
		!note ||
		name.length > 40 ||
		note.length > 80 ||
		!name.isWellFormed() ||
		!note.isWellFormed() ||
		/[\p{Cc}\p{Zl}\p{Zp}]/u.test(name + note) ||
		!/^([0-4]|6)$/.test(input.face)
	)
		throw Error("请核对资料");
	const same = records.filter((r) => r.createRequest === input.request);
	const existing = same[0];
	if (
		same.length > 1 ||
		records.some((r) => r !== existing && r.profile.name && botNameKey(r.profile.name) === key) ||
		(existing &&
			(existing.profile.name !== name ||
				existing.profile.note !== note ||
				existing.profile.face !== input.face ||
				existing.projects.size !== 1))
	)
		throw Error("联系人重名或创建资料已变化");
	return { name, note, existing };
}

// 主聊模型按主聊角色解析：全局默认、项目覆盖均可单独指定，不跟随执行或审查配置。
export function registrationModel(configDir: string, offers: unknown, projectId: string) {
	return resolveFromOffers({ configDir, offers, role: "main", projectId });
}

let creating = false;
export async function register(runtime: ServerRuntime, person: PersonId, ctx: Context, input: Registration) {
	if (creating) throw Error("正在创建");
	creating = true;
	try {
		const owner = String(person);
		const folder = approved(runtime.dataDir);
		if (input.folder !== basename(folder)) throw Error("目录需要核对");
		const path = join(runtime.dataDir, "roamblocks", "contacts.json");
		const previous = existsSync(path) ? readFileSync(path, "utf8") : undefined;
		const book = previous === undefined ? { owner, bots: [] } : JSON.parse(previous);
		const { records } = readBook(book, owner);
		const { name, note, existing } = registrationFor(records, input);
		const by = { kind: "person" as const, person };
		return await runtime.host.root(async (root) => {
			const things = await root.get(Things, {});
			const device = (await root.get(OneThing, { kind: ThisDevice.name })).thing.value;
			const pi = await things.pi({}, root);
			if (!device) throw Error("本机不可用");
			const matches: WorkspaceId[] = [];
			for (const project of new Set(input.projects as WorkspaceId[])) {
				const info = (await root.get(Workspace, { workspace: project })).info.value;
				if (!info.present || info.kind !== Project.name) continue;
				const [status] = await things.archivedOf({ workspaces: [project] }, root);
				if (!status || status.archived) continue;
				const { location } = await nearestDefaults(project, root);
				if (
					location?.kind === "folder" &&
					location.location.machine === device &&
					resolve(location.location.folder) === folder
				)
					matches.push(project);
			}
			if (matches.length > 1) throw Error("多个项目指向同一目录");
			if (existing) {
				const { profile } = existing;
				const info = (await root.get(Workspace, { workspace: profile.id })).info.value;
				const [status] = await things.archivedOf({ workspaces: [profile.id] }, root);
				if (
					!info.present ||
					!info.private ||
					!status ||
					status.archived ||
					info.kind !== SessionWorkspace.name ||
					matches.length !== 1 ||
					info.parent !== matches[0] ||
					existing.projects.get(matches[0]) !== folder
				)
					throw Error("请核对原会话与项目");
				return profile.id;
			}
			const project =
				matches[0] ??
				(
					await makeWorkspace(
						things,
						Project,
						{ workspace: pi, name: basename(folder), input: { folder }, by },
						root,
					)
				).workspace;
			// Pi 1.11.0 listOffers / modelOfferedCheck: resolve the provider thing, never copy credentials.
			const offered = await root.get(SessionModels, { workspace: project, agents: "new" });
			await until(offered.complete, Boolean, root);
			if (!offered.list) throw Error("无法查询本机模型");
			const model = await registrationModel(
				join(runtime.dataDir, "roamblocks"),
				await offered.list({}, root),
				project,
			);
			// Pi Roam 1.11.0 serveSessionWorkspace: private at creation, explicit scratch location.
			const { workspace: id } = await makeWorkspace(
				things,
				SessionWorkspace,
				{
					workspace: project,
					name,
					input: {
						shared: false,
						location: null,
						model: {
							provider: model.provider as ModelChoice["provider"],
							model: model.model as ModelChoice["model"],
							thinking: model.thinking,
						},
					},
					by,
				},
				root,
			);
			book.bots.push({
				id,
				createRequest: input.request,
				name,
				note,
				face: input.face,
				projects: [{ id: project, folder }],
			});
			readBook(book, owner);
			if ((existsSync(path) ? readFileSync(path, "utf8") : undefined) !== previous) throw Error("联系人已变化");
			const tmp = path + "." + randomUUID();
			writeFileSync(tmp, JSON.stringify(book), { flag: "wx", mode: 0o600 });
			renameSync(tmp, path);
			return id;
		}, ctx);
	} finally {
		creating = false;
	}
}
