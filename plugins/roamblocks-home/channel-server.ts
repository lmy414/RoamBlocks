import { readFileSync } from "node:fs";
import { join } from "node:path";
import { type FacetHost, forbidden, type PiRoamPrincipal } from "@earendil-works/pi-roam/v1";
import { admitOwner, ServerRuntime } from "@earendil-works/pi-roam/v1/server";
import { channelLog, repository } from "./channel-log.ts";
import { ChannelRecords } from "./contract.ts";
import { readBook } from "./directory.ts";
import { approved } from "./register.ts";
import { type Target, verifyProjectBot } from "./wake.ts";

// Re-read local grants after Pi's asynchronous permission checks. Never take a file or an owner from the page.
function checkBinding(data: string, { owner, botId, projectId }: Target) {
	const home = join(data, "roamblocks");
	const json = (file: string) => JSON.parse(readFileSync(join(home, file), "utf8"));
	const grant = json("github-loop/config.json");
	if (
		grant.enabled !== true ||
		grant.repository !== repository ||
		grant.owner !== owner ||
		grant.botId !== botId ||
		grant.projectId !== projectId ||
		json("owner.json").owner !== owner
	)
		throw Error();
	const contact = readBook(json("contacts.json"), owner).records.find((r) => r.profile.id === botId);
	if (
		!contact?.profile.face ||
		!contact.profile.name ||
		contact.projects.size !== 1 ||
		![...contact.projects].some(([id, path]) => id === projectId && path === approved(data))
	)
		throw Error();
	return home;
}

export async function readChannel(runtime: ServerRuntime, target: Target & { root: string }, signal?: AbortSignal) {
	try {
		checkBinding(runtime.dataDir, target);
		await verifyProjectBot(runtime, target, signal);
		signal?.throwIfAborted();
		return channelLog(checkBinding(runtime.dataDir, target), target);
	} catch {
		throw forbidden("运行记录不可用，请核对渠道与项目授权");
	}
}

export function serveChannels(host: FacetHost<PiRoamPrincipal>) {
	host.serve(
		ChannelRecords,
		(_params, principal, _admitted, self) => {
			if (principal?.kind !== "person") throw forbidden("仅站长可用");
			const runtime = self.registry(ServerRuntime);
			return {
				read: ({ botId, projectId, root }, ctx) =>
					readChannel(runtime.value, { owner: principal.person, botId, projectId, root }, ctx.abortSignal),
			};
		},
		{ admit: admitOwner, untraced: true },
	);
}
