import { spawn } from "node:child_process";
import { resolve } from "node:path";
import { runNodeTests, testCommand } from "../github-loop/checks.mjs";

const root = resolve(import.meta.dirname, "..");
const tests = process.argv.slice(2);

function launch(args, timeout) {
	return new Promise((resolve, reject) => {
		const [program, parameters] = testCommand(process.execPath, args, timeout);
		const child = spawn(program, parameters, {
			cwd: root,
			stdio: ["ignore", "pipe", "pipe"],
			windowsHide: true,
			timeout,
		});
		child.stdout.pipe(process.stdout, { end: false });
		child.stderr.pipe(process.stderr, { end: false });
		child.once("error", reject);
		child.once("close", (code, signal) => {
			if (code === 0) resolve();
			else reject(Object.assign(Error(`${args.at(-1)}: ${signal ?? code}`), { exitCode: code }));
		});
	});
}

try {
	await runNodeTests(root, launch, tests.length ? tests : undefined);
} catch (error) {
	console.error(error instanceof Error ? error.message : "Node tests timed out");
	process.exitCode = error?.exitCode || 1;
}
