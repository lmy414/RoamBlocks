import {
	method,
	obj,
	oneOf,
	opt,
	Server,
	Session,
	SessionId,
	str,
	unknown,
} from "@earendil-works/pi-roam/v1";
import { bridgePlugin } from "./plugin.ts";

const id = str({ min: 1, max: 200 });
export const Bridge = bridgePlugin.remote("bridge", {
	version: 1,
	params: {},
	hostAddress: () => Server(),
	admission: obj({}),
	methods: {
		invoke: method(
			obj({
				key: id,
				body: unknown(),
				op: oneOf("probe", "create", "verify", "arm", "send", "read", "release"),
			}),
			unknown(),
		),
	},
});
export const Task = bridgePlugin.remote("task", {
	version: 1,
	params: { session: SessionId },
	hostAddress: () => Server(),
	admission: obj({}),
	methods: {
		act: method(
			obj({
				op: oneOf("check", "list", "read", "replace"),
				request: id,
				path: str({ max: 1024 }),
				before: opt(str({ max: 64000 })),
				after: opt(str({ max: 64000 })),
			}),
			unknown(),
		),
	},
});
export const Receipt = bridgePlugin.remote("receipt", {
	version: 1,
	params: { session: SessionId },
	hostAddress: ({ session }) => Session({ session }),
	admission: obj({}),
	methods: { get: method(obj({ request: id }), unknown()) },
});
