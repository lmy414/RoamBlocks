import { randomUUID } from "node:crypto";
import { realpathSync, statSync } from "node:fs";
import { isAbsolute, parse, resolve, sep } from "node:path";
import { physical } from "./desktop-roots.mjs";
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
	str,
} from "./schema.mjs";

const capabilities = [
	"workspace.files.read",
	"workspace.files.write",
	"workspace.terminal",
	"workspace.browser",
	"execute",
	"write",
	"watch",
	"review",
	"deliver",
	"publish",
	"followup",
];
const loops = obj({ development: bool, collection: bool, improvement: bool });
const policy = {
	loops,
	permissions: arr(enumeration(...capabilities)),
	roots: arr(str(2048), 32),
	release: enumeration("manual", "reviewed"),
	reviewMode: enumeration("manual", "automatic"),
	maxReworks: int(0, 3),
};
const profile = { name: str(120), botName: str(120), description: str(2000, 0), avatar: str(100, 0) };
export const fields = { id, projectId: nullable(id), revision: int(1), createdAt: int(), updatedAt: int() };
export const projectSchema = obj({
	...fields,
	...profile,
	...policy,
	botId: id,
	grantVersion: int(1),
	state: enumeration("active", "paused", "archived"),
});
export const projectDefaults = {
	description: "",
	avatar: "",
	loops: { development: false, collection: false, improvement: false },
	permissions: [],
	roots: [],
	release: "manual",
	reviewMode: "manual",
	maxReworks: 2,
};
const desktopDefaults = {
	...projectDefaults,
	permissions: [
		"execute",
		"write",
		"review",
		"workspace.files.read",
		"workspace.terminal",
		"workspace.browser",
	],
};
export const pickRootMethod = "project.pickRoot";
register(pickRootMethod, "从本机桌面原生对话框选择项目目录", obj({}), obj({ path: nullable(str(2048)) }));
const changes = obj({ ...profile, ...policy }, []);
function key(path) {
	return path.normalize("NFC").toLowerCase();
}
function overlaps(a, b) {
	return a === b || a.startsWith(b + sep) || b.startsWith(a + sep);
}
function rootInfo(path) {
	check(isAbsolute(path), "目录必须为绝对路径");
	const real = realpathSync.native(path);
	const stat = statSync(real, { bigint: true });
	check(stat.isDirectory() && real !== parse(real).root, "目录无效");
	return { real, identity: `${stat.dev}:${stat.ino}` };
}
export function rootsFor(service, projectId) {
	const p = service.store.get("project", projectId, null);
	check(p.state === "active", "项目暂停或归档", "FORBIDDEN");
	return p.roots.map((path) => {
		try {
			if (service.desktop?.valid(projectId, path)) return path;
			const info = rootInfo(path);
			if (info.real === path && service.trustedRoots.get(path) === info.identity) return path;
		} catch {}
		return check(false, "目录授权失效", "FORBIDDEN");
	});
}
export function trustedRoots(paths, protectedPaths, desktop = false) {
	const map = new Map();
	const protectedRoots = paths.length
		? protectedPaths
				.filter(Boolean)
				.flatMap((p) =>
					desktop ? [key(resolve(p)), key(physical(resolve(p)))] : [key(realpathSync.native(p))],
				)
		: [];
	for (const path of paths) {
		const { real, identity } = rootInfo(path);
		check(!protectedRoots.some((p) => overlaps(key(real), p)), "项目根与服务文件或配置重叠", "FORBIDDEN");
		map.set(real, identity);
	}
	return map;
}
function settings(service, values, previous, changeRoots = true) {
	const self = previous?.id;
	let picked;
	const desktop = service.desktop;
	const roots = [];
	const others = service.store.all("project", null, (p) => p.id !== self);
	const used = others.flatMap((p) => p.roots.map(key));
	for (const path of values.roots) {
		if (desktop) {
			if (changeRoots && desktop.picked(path)) {
				picked = desktop.claim(path);
			} else if (!previous?.roots.includes(path)) {
				check(false, "请通过本机目录选择器选择目录", "FORBIDDEN");
			} else if (changeRoots && !desktop.valid(self, path)) {
				try {
					const info = rootInfo(path);
					check(
						info.real === path && service.trustedRoots.get(path) === info.identity,
						"目录未获本机授权",
						"FORBIDDEN",
					);
				} catch {
					check(false, "目录授权失效，请重新选择", "FORBIDDEN");
				}
			}
			check(!used.some((other) => overlaps(other, key(path))), "项目目录重叠", "CONFLICT");
			used.push(key(path));
			roots.push(path);
			continue;
		}
		let info;
		try {
			info = rootInfo(path);
		} catch {
			check(false, "目录不可用");
		}
		check(service.trustedRoots.get(info.real) === info.identity, "目录未获本机授权", "FORBIDDEN");
		check(!used.some((other) => overlaps(other, key(info.real))), "项目目录重叠", "CONFLICT");
		used.push(key(info.real));
		roots.push(info.real);
	}
	const name = values.name.trim();
	const botName = values.botName.trim();
	check(name && botName, "名称不能为空");
	check(
		!others.some((p) => key(p.name) === key(name) || key(p.botName) === key(botName)),
		"项目或 Bot 名称重复",
		"CONFLICT",
	);
	const permissions = values.permissions;
	check(new Set(permissions).size === permissions.length, "权限重复");
	check(!permissions.includes("write") || permissions.includes("execute"), "写入需要执行权限");
	check(
		!permissions.includes("workspace.files.write") || permissions.includes("workspace.files.read"),
		"文件写入需要读取权限",
	);
	return { data: { ...values, name, botName, roots }, picked };
}
function withInteractiveWrite(data, enabled) {
	data.permissions = data.permissions.filter((item) => item !== "workspace.files.write");
	if (enabled) data.permissions.push("workspace.files.write");
}
function checkDesktopPolicy(params, previous = desktopDefaults) {
	for (const field of ["permissions", "loops", "release", "reviewMode", "maxReworks"]) {
		if (Object.hasOwn(params, field))
			check(
				JSON.stringify(params[field]) === JSON.stringify(previous[field]),
				"桌面项目保持既有策略",
				"FORBIDDEN",
			);
	}
}
register(
	"project.template",
	"读取默认项目模板",
	obj({}),
	obj({ ...policy, description: profile.description, avatar: profile.avatar }),
	({ service }) => (service.desktop ? desktopDefaults : projectDefaults),
);
register("project.list", "列出项目和 Bot", page(), list(projectSchema), ({ store }, params) =>
	store.page("project", null, params),
);
register("project.get", "读取项目及权限", obj({}), projectSchema, ({ project }) => project, project);
register(
	"project.create",
	"建立项目、Bot 和四个长期会话",
	obj({ ...profile, ...policy }, ["name", "botName"]),
	projectSchema,
	(ctx) => {
		const { service, store, params } = ctx;
		const defaults = service.desktop ? desktopDefaults : projectDefaults;
		if (service.desktop) checkDesktopPolicy(params);
		const { data, picked } = settings(service, { ...defaults, ...params });
		if (service.desktop) withInteractiveWrite(data, !!picked);
		const p = store.add("project", null, { ...data, state: "active", botId: randomUUID(), grantVersion: 1 });
		if (service.desktop) {
			service.desktop.mark(p.id);
			service.desktop.refresh(p.id, p.roots, picked, ctx.afterCommit);
		}
		for (const [role, title] of Object.entries({
			main: p.botName,
			listener: "项目监听",
			planner: "项目统筹",
			reviewer: "独立审查",
		})) {
			store.add("session", p.id, { role, title, taskId: null, nativeSessionId: null, archived: false });
		}
		return p;
	},
	change,
);
register(
	"project.update",
	"编辑项目资料、目录授权及三个循环",
	obj({ revision: revision.revision, changes }),
	projectSchema,
	(ctx) => {
		const { project: p, store, params, service } = ctx;
		check(Object.keys(params.changes).length, "缺少修改项");
		const desktopProject = service.desktop?.owns(p.id);
		if (desktopProject) checkDesktopPolicy(params.changes, p);
		const { data: next, picked } = settings(
			service,
			{ ...p, ...params.changes },
			p,
			Object.hasOwn(params.changes, "roots"),
		);
		if (desktopProject)
			withInteractiveWrite(
				next,
				next.roots.length > 0 && (!!picked || p.permissions.includes("workspace.files.write")),
			);
		const changed =
			!!picked ||
			["roots", "permissions", "loops", "release", "reviewMode", "maxReworks"].some(
				(k) => JSON.stringify(p[k]) !== JSON.stringify(next[k]),
			);
		const grantVersion = p.grantVersion + Number(changed);
		const updated = store.update("project", p, { ...next, grantVersion }, params.revision);
		service.desktop?.refresh(p.id, next.roots, picked, ctx.afterCommit);
		if (p.botName !== updated.botName) {
			const session = store.all("session", p.id, (s) => s.role === "main")[0];
			store.update("session", session, { title: updated.botName });
		}
		if (changed) ctx.afterCommit(() => service.revoke(p.id));
		return updated;
	},
	projectChange,
);
register(
	"project.state",
	"暂停、归档或恢复项目",
	obj({ revision: revision.revision, state: projectSchema.properties.state }),
	projectSchema,
	(ctx) => {
		const { project: p, store, params, service } = ctx;
		check(p.state !== params.state, "项目状态未变化", "CONFLICT");
		const updated = store.update(
			"project",
			p,
			{ state: params.state, grantVersion: p.grantVersion + 1 },
			params.revision,
		);
		ctx.afterCommit(() => service.revoke(p.id));
		return updated;
	},
	projectChange,
);
