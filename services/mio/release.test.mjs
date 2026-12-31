import assert from "node:assert/strict";
import { mkdtempSync, readFileSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { fixture, until } from "./fixture.mjs";
import { recordReceipt } from "./receipt.mjs";
import { createRelease } from "./release.mjs";
import { digest } from "./store.mjs";

test("版本交接核验原审批、清单、真实状态及独立回执", async (t) => {
	const dir = realpathSync.native(mkdtempSync(join(tmpdir(), "mio-release-")));
	t.after(() => rmSync(dir, { recursive: true, force: true }));
	const config = { directory: dir, manifests: {} };
	for (const v of ["v1", "v2"]) {
		const manifest = JSON.stringify({ version: v });
		writeFileSync(join(dir, `${v}.manifest.json`), manifest);
		config.manifests[v] = digest(manifest);
	}
	const set = (v) => writeFileSync(join(dir, "state.json"), JSON.stringify(v));
	set({ current: "v1", previous: null, next: "v2" });
	const { call, read, restart } = await fixture(t, { release: createRelease(config), protectedPaths: [dir] });
	const a = await call("release.request", { kind: "update", target: "v2" });
	const approve = { id: a.id, revision: 1, decision: "approve" };
	await call("approval.decide", approve);
	const get = async () => (await read("approval.list")).items[0];
	const pending = await until(get, (a) => a.state === "uncertain");
	const reconcile = { id: a.id, revision: pending.revision };
	await call("release.reconcile", reconcile, undefined, "waiting", "UNAVAILABLE");
	set({ current: "v2", previous: "v1", next: null });
	await restart();
	await call("release.reconcile", reconcile, undefined, "no-ref", "UNAVAILABLE");
	const req = JSON.parse(readFileSync(join(dir, `${a.id}.request.json`)));
	const receiptPath = join(dir, `${a.id}.receipt.json`);
	writeFileSync(receiptPath, JSON.stringify({ ...req, id: "other", current: "v2", outcome: "success" }));
	await call("release.reconcile", reconcile, undefined, "invalid", "CONFLICT");
	rmSync(receiptPath);
	const manifest = join(dir, "v2.manifest.json");
	const raw = readFileSync(manifest);
	writeFileSync(manifest, "altered");
	assert.throws(() => recordReceipt(config, a.id, "success"));
	writeFileSync(manifest, raw);
	recordReceipt(config, a.id, "success");
	assert.equal((await call("release.reconcile", reconcile)).state, "approved");
	assert.throws(() => recordReceipt(config, a.id, "success"));
	const rollback = await call("release.request", { kind: "rollback", target: "v1" });
	await call("approval.decide", { ...approve, id: rollback.id });
	const next = await until(
		async () => (await read("approval.list")).items[1],
		(a) => a.state === "uncertain",
	);
	recordReceipt(config, rollback.id, "failed");
	assert.equal((await call("release.reconcile", { id: next.id, revision: next.revision })).state, "failed");
	assert.equal((await read("release.status")).current, "v2");
});
