import { execFile } from "node:child_process";
import { check, Fault } from "./schema.mjs";

export function folderDialog(executable) {
	return (signal) =>
		new Promise((resolve, reject) => {
			if (signal.aborted) return reject(new Fault("CANCELLED", "目录选择已取消"));
			// Wait for process exit, including on cancellation, before allowing another dialog.
			const child = execFile(
				executable,
				["--pick-root"],
				{
					windowsHide: true,
					maxBuffer: 16384,
					timeout: 5 * 60 * 1000,
					env: { SystemRoot: process.env.SystemRoot },
				},
				(error, stdout) => {
					signal.removeEventListener("abort", abort);
					try {
						check(!signal.aborted, "目录选择已取消", "CANCELLED");
						check(error?.code !== 2, "仅允许本机固定磁盘目录", "FORBIDDEN");
						check(!error, "本机目录选择器不可用", "UNAVAILABLE");
						const path = JSON.parse(stdout);
						check(path === null || typeof path === "string", "本机目录选择器返回无效结果", "UNAVAILABLE");
						resolve(path);
					} catch (e) {
						reject(e instanceof Fault ? e : new Fault("UNAVAILABLE", "本机目录选择器不可用"));
					}
				},
			);
			const abort = () => child.kill();
			signal.addEventListener("abort", abort, { once: true });
		});
}
