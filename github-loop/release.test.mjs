import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import {
	copyFileSync,
	existsSync,
	mkdirSync,
	mkdtempSync,
	rmSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";

test("the ordinary stage command cannot create a production candidate from a local branch", (t) => {
	const root = mkdtempSync(join(tmpdir(), "rb-release-"));
	t.after(() => rmSync(root, { recursive: true, force: true }));
	for (const part of ["scripts", "plugins/roamblocks-home"])
		mkdirSync(join(root, part), { recursive: true });
	for (const name of [
		"scripts/release.mjs",
		"plugins/roamblocks-home/release.ts",
	])
		copyFileSync(new URL("../" + name, import.meta.url), join(root, name));
	const base = join(root, ".local", "rb-releases");
	const r = spawnSync(process.execPath, ["scripts/release.mjs", "stage"], {
		cwd: root,
		encoding: "utf8",
		windowsHide: true,
	});
	assert.equal(r.status, 1);
	assert.match(r.stderr, /ERR_ASSERTION/);
	assert.equal(existsSync(join(base, "state.json")), false);
	assert.equal(existsSync(join(base, "switch.lock")), false);
});
