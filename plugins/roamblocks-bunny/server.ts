import { allow, constant, defineFacet, deny, forbidden, type SessionId, Workspace } from "@earendil-works/pi-roam/v1";
import { callerKey, OwnerAccess, ServerRuntime, SessionAccess, Things } from "@earendil-works/pi-roam/v1/server";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import { Manager, ManagerWorker } from "./contract.ts";

const refused = "仅站长可管理有读取权限的会话。";

export default defineFacet((host) => {
	host.serve(
		Manager,
		({ session }, principal, _admitted, self) => {
			if (principal?.kind !== "person") throw forbidden(refused);
			const person = principal.person;
			const key = callerKey(principal);
			const runtime = self.registry(ServerRuntime);
			return {
				read: (_args, ctx) =>
					runtime.value.host.root(async (root) => {
						const worker = await root.get(ManagerWorker, { session });
						return worker.read({ person }, root);
					}, ctx),
				run: (command, ctx) =>
					runtime.value.host.root(async (root) => {
						if (command.kind === "link") {
							const target = command.session as SessionId;
							if (session === target) throw forbidden("总管不能绑定自身。");
							const things = await root.get(Things, {});
							const [status] = await things.archivedOf({ workspaces: [target] }, root);
							// A permanently removed session can only be unlinked. The worker checks the existing relation.
							if (status || !command.remove) {
								if (!status || status.archived) throw forbidden("目标会话已归档或不存在。");
								const place = await root.get(Workspace, { workspace: target });
								const access = await root.get(SessionAccess, { session: target, callerKey: key });
								if (
									place.info.value.kind !== SessionWorkspace.name ||
									!access.answer.value?.ticks.includes("read")
								) {
									throw forbidden("目标会话不存在或无读取权限。");
								}
							}
						}
						const worker = await root.get(ManagerWorker, { session });
						return worker.run({ person, command }, root);
					}, ctx),
			};
		},
		{
			admit: ({ session }, principal, self) => {
				if (principal.kind !== "person") return constant(deny(refused));
				const key = callerKey(principal);
				const owner = self.get(OwnerAccess, { callerKey: key }).owner;
				const access = self.get(SessionAccess, { session, callerKey: key }).answer;
				return self.derive([owner, access], ([isOwner, answer]) =>
					isOwner && answer?.ticks.includes("read") ? allow({}) : deny(refused),
				);
			},
		},
	);
});
