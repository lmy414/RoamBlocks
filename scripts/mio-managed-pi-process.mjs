// Loaded only in the isolated CLI and its children, before Pi or its SDKs capture fetch.
import path from "node:path";
import process from "node:process";

const fetchDirect = globalThis.fetch;
globalThis.fetch = (input, init) => {
	const url = new URL(input instanceof Request ? input.url : input);
	if (url.protocol !== "http:" || url.hostname !== "127.0.0.1" || url.username || url.password) {
		return Promise.reject(Error("托管 Pi 仅允许本机回环请求"));
	}
	// Reject both cross-origin and same-origin redirects; provider headers must reach only their own endpoint.
	return fetchDirect(input, { ...init, redirect: "error" });
};

if (
	process.env.MIO_MANAGED_CLI &&
	!path.relative(process.env.MIO_MANAGED_CLI, process.argv[1] || ".") &&
	process.argv.includes("server")
) {
	// The launcher alone holds this pipe open. Do not signal anything by PID after losing the parent.
	process.stdin.resume();
	process.stdin.once("end", () => {
		if (!process.emit("SIGTERM")) process.exit(1);
		setTimeout(() => process.exit(1), 10000).unref();
	});
}
