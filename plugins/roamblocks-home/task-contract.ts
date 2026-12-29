import { bool, int, method, obj, oneOf, opt, Server, Session, SessionId, str } from "@earendil-works/pi-roam/v1";
import { homePlugin as home } from "./plugin.ts";
// Only the session's own worker calls the server. The task, project and round come from the host.
export const TaskFiles = home.remote("task-files", {
	version: 1,
	params: { session: SessionId },
	hostAddress: () => Server(),
	admission: obj({}),
	methods: {
		act: method(
			obj({
				round: int({ min: 1 }),
				op: oneOf("check", "list", "read", "change"),
				path: str({ max: 1000 }),
				offset: opt(int({ min: 1 })),
				before: opt(str()),
				after: opt(str()),
			}),
			str(),
		),
	},
});
export const TaskControl = home.remote("task-control", {
	version: 1,
	params: { session: SessionId },
	hostAddress: ({ session }) => Session({ session }),
	state: { busy: bool() },
	admission: obj({}),
	methods: {
		run: method(
			obj({ text: str(), worker: str(), round: int({ min: 1 }) }),
			obj({ text: str(), failed: bool(), submission: str() }),
		),
		idle: method(obj({ worker: str() }), bool()),
	},
});
