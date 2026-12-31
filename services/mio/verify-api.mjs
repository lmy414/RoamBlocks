import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { contract } from "./contract.mjs";

const dir = mkdtempSync(join(tmpdir(), "mio-methods-"));
const log = join(dir, "methods");
const evidence = new URL("./api-evidence.json", import.meta.url);
const full = !!(process.env.MIO_BROWSER && process.env.MIO_TERMINAL);
const record = process.argv.includes("--record");
try {
	const run = spawnSync(process.execPath, ["--test", "--test-concurrency=1", "*.test.mjs"], {
		cwd: fileURLToPath(new URL(".", import.meta.url)),
		env: { ...process.env, MIO_API_EVIDENCE: log },
		stdio: "inherit",
	});
	assert.equal(run.status, 0, "服务集成测试失败");
	const api = contract();
	const methods = { ...api.methods, ...api.websocket.streams.methods };
	const observed = new Map();
	for (const line of readFileSync(log, "utf8").trim().split("\n")) {
		const [name, test] = JSON.parse(line);
		assert.ok(Object.hasOwn(methods, name), `调用了未声明接口 ${name}`);
		if (!observed.has(name)) observed.set(name, new Set());
		observed.get(name).add(test);
	}
	const names = Object.keys(methods).sort();
	const results = Object.fromEntries(names.map((name) => [name, [...(observed.get(name) ?? [])].sort()]));
	if (record) {
		assert.ok(full, "生成完整证据需要 Chromium 和终端");
		assert.deepEqual(
			names.filter((name) => !observed.has(name)),
			[],
			"存在未实测接口",
		);
		writeFileSync(evidence, `${JSON.stringify(results, null, 2)}\n`);
	}
	const expected = JSON.parse(readFileSync(evidence, "utf8"));
	assert.deepEqual(Object.keys(expected), names, "静态证据与契约不一致");
	const missing = [];
	const nativeTests = new Set(
		names
			.filter((n) => ["workspace.browser", "workspace.terminal"].includes(methods[n].capability))
			.flatMap((n) => expected[n]),
	);
	for (const name of names) {
		assert.ok(expected[name].length, `没有实测证据 ${name}`);
		if (!full && ["workspace.browser", "workspace.terminal"].includes(methods[name].capability)) continue;
		if (!observed.has(name)) missing.push(name);
		else
			assert.deepEqual(
				results[name],
				full ? expected[name] : expected[name].filter((t) => !nativeTests.has(t)),
				`实测场景已变化 ${name}`,
			);
	}
	assert.deepEqual(missing, [], "应测方法缺少调用记录");
	console.log(`实测方法 ${observed.size} / ${names.length}`);
} finally {
	rmSync(dir, { force: true, recursive: true });
}
