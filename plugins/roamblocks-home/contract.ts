import {
	arr,
	bool,
	int,
	lit,
	marked,
	method,
	obj,
	opt,
	plugin,
	type Schema,
	Server,
	str,
	union,
	unknown,
} from "@earendil-works/pi-roam/v1";
import { Project } from "@earendil-works/pi-roam/v1/coding";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import type { ChannelLog } from "./channel-log.ts";
import type { Directory } from "./contacts.ts";
import type { Page } from "./memory.ts";

import { homePlugin as home } from "./plugin.ts";
export { home };
export const bot = plugin("dev.roamblocks.lead").mark("bot", bool(), false);
const list = {
	kinds: [SessionWorkspace],
	depth: "below" as const,
	sort: [{ by: "touchedAt" as const, dir: "desc" as const }],
};
export const Projects = home.selection("projects", {
	...list,
	kinds: [Project],
});
export const Bots = home.selection("bots", {
	...list,
	where: marked(bot, true),
});
export type TreeView = {
	rows: { id: string; label: string; branch: string; base: string; inUse: boolean }[];
	active?: string;
	status?: { head: string; ahead: number; count: number; changes: string[] };
	problem?: string;
};
export type Task = {
	delivery?: {
		automation?: { request: string };
		room?: { phase: string; session?: string };
		issues: number[];
		branch?: string;
		head?: string;
		base?: string;
		pr?: number;
		merged?: string;
		released?: boolean;
		hold?: string;
	};
	treeId?: string;
	branch?: string;
	usesContact: boolean;
	botId?: string;
	projectId?: string;
	botName?: string;
	projectName?: string;
	id: string;
	brief: string;
	round: number;
	worker: string;
	state: "queued" | "running" | "pending" | "review" | "blocked" | "closed";
	write: boolean;
	steps: { at: number; round: number; text: string }[];
};
export type View = {
	root: string;
	busy: boolean;
	messages: {
		at: number;
		author: "owner" | "bunny" | "worker";
		task?: string;
		round?: number;
		text: string;
	}[];
	tasks: Task[];
};
export type Change = {
	issues?: string;
	treeId?: string;
	botId?: string;
	projectId?: string;
	kind: "chat" | "assign" | "revise" | "accept";
	request: string;
	text: string;
	task?: string;
	round?: number;
	write?: boolean;
};
export type Snapshot = View & {
	directory: Directory;
	folder: string;
	version: string;
	notes: string;
	next?: string;
	upcoming?: string;
	previous?: string;
	errors: number;
	activation?: string;
	installing?: boolean;
	problem?: boolean;
};
// Earlier coordinators ignore checkout identity and could run a revision in the main checkout.
export function unsafeRollback(view: Pick<Snapshot, "previous" | "tasks">) {
	return (
		!!view.previous &&
		(view.tasks.some((t) => t.delivery && !t.delivery.released) ||
			(["0.4.0", "0.3.1", "0.3.0"].includes(view.previous) &&
				view.tasks.some((t) => t.branch && t.state !== "closed")))
	);
}
const id = str({ min: 1, max: 100 });
export const ChannelRecords = home.remote("channel-records", {
	version: 1,
	params: {},
	hostAddress: () => Server(),
	admission: obj({}),
	methods: {
		read: method(obj({ root: id, botId: id, projectId: id }), unknown() as Schema<ChannelLog>),
	},
});
export type ProjectScope = { root: string; botId: string; projectId: string };
export type IsolatedRun = {
	id: string;
	issue: number;
	label: string;
	state:
		| "working"
		| "verifying"
		| "reviewing"
		| "waiting"
		| "decision"
		| "stalled"
		| "failed"
		| "idle"
		| "offline"
		| "unknown";
	lastActivity?: number;
	canOpen: boolean;
	binding?: string;
};
export type ListenerView = {
	status: string;
	log?: ChannelLog;
	stages?: { task: string; round: number; status: string }[];
};
const projectScope = { root: id, botId: id, projectId: id };
export const ProjectNavigation = home.remote("project-navigation", {
	version: 1,
	params: {},
	hostAddress: () => Server(),
	admission: obj({}),
	methods: {
		listener: method(obj({ ...projectScope, detail: bool() }), unknown() as Schema<ListenerView>),
		task: method(obj({ ...projectScope, task: id, round: int({ min: 1 }), session: id }), bool()),
		runs: method(obj(projectScope), unknown() as Schema<IsolatedRun[]>),
		openRun: method(obj({ ...projectScope, id, binding: id }), bool()),
	},
});
// A revision identifies a row, never its authority. The server resolves the instance on every operation.
export type RunMessage = { role: "user" | "assistant" | "tool"; text: string; at?: number };
export type RunChat = {
	revision: string;
	messages: RunMessage[];
	busy: boolean;
	canSend: boolean;
	canStop: boolean;
};
export const RunConversation = home.remote("isolated-conversation", {
	version: 1,
	params: { ...projectScope, id, binding: id },
	hostAddress: () => Server(),
	admission: obj({}),
	methods: {
		read: method(obj({ revision: opt(id) }), unknown() as Schema<RunChat>),
		send: method(obj({ revision: id, requestId: id, text: str({ min: 1, max: 16000 }) })),
		stop: method(obj({ revision: id })),
	},
});
const snapshot = unknown() as Schema<Snapshot>;
export const Home = home.remote("coordinator", {
	version: 1,
	params: {},
	hostAddress: () => Server(),
	admission: obj({}),
	methods: {
		read: method(obj({}), snapshot),
		memory: method(
			obj({
				root: id,
				kind: union([lit("bunny"), lit("bot"), lit("project")]),
				scope: id,
				op: id,
				id: opt(str({ max: 160 })),
				text: opt(str({ max: 16000 })),
				title: opt(str({ max: 200 })),
				revision: opt(int({ min: 1 })),
				request: opt(id),
				flag: opt(bool()),
			}),
			unknown() as Schema<Page>,
		),
		tree: method(
			obj({
				root: id,
				botId: id,
				projectId: id,
				op: union([lit("list"), lit("ensure"), lit("create"), lit("use"), lit("release")]),
				id: opt(id),
				label: opt(str({ min: 1, max: 32 })),
			}),
			unknown() as Schema<TreeView>,
		),
		create: method(
			obj({
				root: id,
				request: id,
				name: str({ min: 1, max: 40 }),
				note: str({ min: 1, max: 80 }),
				face: id,
				folder: id,
				projects: arr(id),
			}),
			id,
		),
		ready: method(obj({ root: id, version: id, activation: id })),
		send: method(
			obj({
				root: id,
				command: obj({
					kind: union([lit("chat"), lit("assign"), lit("revise"), lit("accept")]),
					request: id,
					text: str({ min: 1, max: 16000 }),
					task: opt(id),
					botId: opt(id),
					treeId: opt(id),
					issues: opt(str({ min: 1, max: 240 })),
					projectId: opt(id),
					round: opt(int({ min: 1 })),
					write: opt(bool()),
				}),
			}),
			snapshot,
		),
		install: method(obj({ root: id, version: id, rollback: bool() })),
	},
});
