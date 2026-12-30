import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdirSync, mkdtempSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import type { TestContext } from "node:test";
import { BACKGROUND_CONTEXT as background, sessionOf, withAbortSignal } from "@earendil-works/pi-roam/v1";
import { Machines } from "@earendil-works/pi-roam/v1/environments";
import { makeWorkspace, Things } from "@earendil-works/pi-roam/v1/server";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import { ids, owner, type TestServer, testModelProvider } from "@earendil-works/pi-roam/v1/testing";
import { connect } from "./testing.ts";

export function repository(t: TestContext) {
	const root = realpathSync(mkdtempSync(join(tmpdir(), "bunny-features-")));
	t.after(() => rmSync(root, { recursive: true, force: true }));
	const repo = join(root, "fixture");
	mkdirSync(repo);
	function git(...args: string[]) {
		return execFileSync("git", ["-c", "core.hooksPath=empty-hooks", ...args], {
			cwd: repo,
			encoding: "utf8",
			windowsHide: true,
			env: {
				PATH: process.env.PATH,
				SystemRoot: process.env.SystemRoot,
				GIT_CONFIG_GLOBAL: process.platform === "win32" ? "NUL" : "/dev/null",
				GIT_CONFIG_NOSYSTEM: "1",
				GIT_TERMINAL_PROMPT: "0",
			},
		}).trim();
	}
	git("init", "-b", "main", "--template=");
	git("config", "user.name", "Fixture");
	git("config", "user.email", "fixture@example.invalid");
	writeFileSync(join(repo, "sample.txt"), "fixture-input");
	git("add", "sample.txt");
	git("commit", "-m", "fixture");
	return { repo, git, base: git("rev-parse", "HEAD") };
}

// testing.ts 默认创建无位置会话。这里通过 Pi 的位置选择器指定临时仓库。
export async function locatedSession(server: TestServer, folder: string, script: string[]) {
	const ctx = withAbortSignal(AbortSignal.timeout(36000), background);
	const by = await owner(server, ctx);
	const home = await server.host.root(async (c) => (await c.get(Things, {})).pi({}, c), ctx);
	const client = await server.client(by, ctx);
	const machine = await client.root(async (c) => {
		const watch = await (await c.get(Machines, { workspace: home })).machines.watch(c);
		await watch.stop();
		assert.equal(watch.value.rows.length, 1);
		const [device] = watch.value.rows;
		assert.ok(device);
		return device.machine;
	}, ctx);
	const provider = await testModelProvider(server, { workspace: home, by, script }, ctx);
	const { workspace } = await server.host.root(
		async (c) =>
			makeWorkspace(
				await c.get(Things, {}),
				SessionWorkspace,
				{
					workspace: home,
					name: "工作树测试",
					input: {
						shared: false,
						model: { provider, model: ids.model("faux-1"), thinking: "off" },
						location: { kind: "folder", location: { machine, folder } },
					},
					by: { kind: "person", person: by.person },
				},
				c,
			),
		ctx,
	);
	return connect(server, sessionOf(workspace));
}
