import type { Memory } from "./memory.ts";
import type { Assignment } from "./queue.ts";
import type { Space } from "./state.ts";
import type { TaskTree } from "./worktree.ts";

export type { Assignment, Memory, Space, TaskTree };

export type TaskEvent = {
	seq: number;
	round: number;
	status: string;
	createdAt: number;
	data: Record<string, unknown>;
};

export type Dashboard = {
	enabled: boolean;
	spaces: Space[];
	tasks: Assignment[];
	events: Record<string, TaskEvent[]>;
	memories: Memory[];
	trees: TaskTree[];
	capture?: {
		enabled: boolean;
		available: boolean;
		candidates: { id: string; title: string; text: string; createdAt: number }[];
	};
};

export type Command =
	| { kind: "capture"; enabled: boolean }
	| { kind: "acceptCandidate"; id: string; title: string; text: string; space?: string }
	| { kind: "discardCandidate"; id: string }
	| { kind: "decide"; id: string; round: number; approve: boolean; note: string }
	| { kind: "link"; id: string; session: string; remove: boolean }
	| { kind: "space"; name: string; requestId: string }
	| {
			kind: "remember";
			title: string;
			text: string;
			tags: string[];
			pinned: boolean;
			space?: string;
			requestId: string;
	  }
	| { kind: "edit"; id: string; revision: number; title: string; text: string; tags: string[]; pinned: boolean }
	| { kind: "forget"; id: string; revision: number }
	| {
			kind: "merge";
			ids: string[];
			revisions: number[];
			title: string;
			text: string;
			tags: string[];
			requestId: string;
	  };

import {
	arr,
	bool,
	int,
	lit,
	method,
	obj,
	opt,
	PersonId,
	type Schema,
	Server,
	Session,
	SessionId,
	str,
	union,
	unknown,
} from "@earendil-works/pi-roam/v1";
import { bunnyPlugin } from "./plugin.ts";

const id = str({ min: 1 });
const version = int({ min: 1 });
const requestId = id;
const content = { title: id, text: id, tags: arr(id) };
const command = union([
	obj({ kind: lit("capture"), enabled: bool() }),
	obj({ kind: lit("acceptCandidate"), id, title: id, text: id, space: opt(id) }),
	obj({ kind: lit("discardCandidate"), id }),
	obj({ kind: lit("decide"), id, round: version, approve: bool(), note: id }),
	obj({ kind: lit("link"), id, session: SessionId, remove: bool() }),
	obj({ kind: lit("space"), name: id, requestId }),
	obj({ kind: lit("remember"), ...content, pinned: bool(), space: opt(id), requestId }),
	obj({ kind: lit("edit"), id, revision: version, ...content, pinned: bool() }),
	obj({ kind: lit("forget"), id, revision: version }),
	obj({ kind: lit("merge"), ids: arr(id), revisions: arr(version), ...content, requestId }),
]) as Schema<Command>;

// The worker builds this snapshot from the typed local store. The page imports no Node modules.
const dashboard = unknown() as Schema<Dashboard>;

export const Manager = bunnyPlugin.remote("manager", {
	version: 1,
	params: { session: SessionId },
	hostAddress: () => Server(),
	admission: obj({}),
	methods: {
		read: method(obj({}), dashboard),
		run: method(command),
	},
});

export const ManagerWorker = bunnyPlugin.remote("manager-worker", {
	version: 1,
	params: { session: SessionId },
	hostAddress: ({ session }) => Session({ session }),
	admission: obj({}),
	methods: {
		read: method(obj({ person: PersonId }), dashboard),
		run: method(obj({ person: PersonId, command })),
	},
});
