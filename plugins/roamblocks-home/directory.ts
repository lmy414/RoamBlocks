import { existsSync, readFileSync, realpathSync, statSync } from "node:fs";
import { basename, isAbsolute, join, resolve } from "node:path";
import { type Context, Workspace, type WorkspaceId } from "@earendil-works/pi-roam/v1";
import { Project } from "@earendil-works/pi-roam/v1/coding";
import { ThisDevice } from "@earendil-works/pi-roam/v1/environments";
import { OneThing, type ServerRuntime, Things } from "@earendil-works/pi-roam/v1/server";
import { nearestDefaults } from "@earendil-works/pi-roam/v1/server/sessions";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import type { Directory, Profile } from "./contacts.ts";

function image(data: unknown) {
	return typeof data === "string" &&
		data.length <= 131072 &&
		/^data:image\/(?:png|jpeg|webp);base64,[a-zA-Z0-9+/]+={0,2}$/.test(data)
		? data
		: undefined;
}
function id(value: unknown) {
	if (typeof value !== "string" || !value || value.length > 128) throw Error("缺少身份");
	return value as WorkspaceId;
}
function short(value: unknown) {
	return typeof value === "string" ? value.trim().slice(0, 80) : undefined;
}
type Binding = { id: WorkspaceId; folder: string };
export function readBook(value: unknown, owner: string) {
	const data = value as {
		owner: string;
		bunnyAvatar?: string;
		bots: Array<Partial<Profile> & { projects?: Binding[]; createRequest?: string }>;
	};
	if (!owner || data.owner !== owner || !Array.isArray(data.bots)) throw Error("联系人归属不明");
	const bound = new Set<WorkspaceId>();
	const records = data.bots.map((entry) => {
		const primary = id(entry.id);
		const sessions = (entry.sessions ?? []).map(id);
		for (const key of [primary, ...sessions]) {
			if (bound.has(key)) throw Error("会话重复绑定");
			bound.add(key);
		}
		const profile: Profile = {
			id: primary,
			sessions,
			name: short(entry.name),
			note: short(entry.note),
			avatar: image(entry.avatar),
			face: entry.face,
			folders: [],
		};
		const projects = new Map<WorkspaceId, string>();
		for (const project of entry.projects ?? []) {
			const path = project.folder;
			if (typeof path !== "string" || !isAbsolute(path) || /^[/\\]{2}/.test(path)) continue;
			const key = id(project.id);
			if (projects.has(key) && projects.get(key) !== resolve(path)) throw Error("项目目录冲突");
			projects.set(key, resolve(path));
		}
		return { profile, projects, createRequest: entry.createRequest };
	});
	return { records, bunnyAvatar: image(data.bunnyAvatar) };
}

// The owner file grants display only. Project locations come from Pi's fixed session defaults.
// Never hand the page a full local path, or derive permissions from another open workspace.
export async function readDirectory(runtime: ServerRuntime, owner: string, ctx: Context): Promise<Directory> {
	const file = join(runtime.dataDir, "roamblocks", "contacts.json");
	if (!existsSync(file)) return { bots: [] };
	try {
		const { records, bunnyAvatar } = readBook(JSON.parse(readFileSync(file, "utf8")), owner);
		await runtime.host.root(async (root) => {
			const things = await root.get(Things, {});
			const device = (await root.get(OneThing, { kind: ThisDevice.name })).thing.value;
			if (!device) return;
			for (const { profile, projects } of records) {
				for (const [project, allowed] of projects) {
					try {
						const [status] = await things.archivedOf({ workspaces: [project] }, root);
						if (!status || status.archived) continue;
						const info = (await root.get(Workspace, { workspace: project })).info.value;
						if (!info.present || info.kind !== Project.name) continue;
						const { location } = await nearestDefaults(project, root);
						if (location?.kind !== "folder" || location.location.machine !== device) continue;
						const folder = location.location.folder;
						if (!isAbsolute(folder) || /^[/\\]{2}/.test(folder) || resolve(folder) !== allowed) continue;
						if (realpathSync(allowed) !== allowed || !statSync(allowed).isDirectory() || !basename(allowed))
							continue;
						profile.folders.push({ project, label: basename(allowed) });
						if (
							profile.face &&
							projects.size === 1 &&
							allowed ===
								resolve(
									JSON.parse(readFileSync(join(runtime.dataDir, "roamblocks", "config.json"), "utf8")).project,
								)
						) {
							const info = (await root.get(Workspace, { workspace: profile.id })).info.value;
							const [state] = await things.archivedOf({ workspaces: [profile.id] }, root);
							profile.engineering = !!(
								state &&
								!state.archived &&
								info.present &&
								info.private &&
								info.parent === project &&
								info.kind === SessionWorkspace.name
							);
						}
					} catch {
						/* Missing or revoked associations disappear individually. */
					}
				}
			}
		}, ctx);
		return { bots: records.map((r) => r.profile), bunnyAvatar };
	} catch {
		return { bots: [], invalid: true };
	}
}
