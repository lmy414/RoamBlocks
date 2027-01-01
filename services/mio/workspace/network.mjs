import { request } from "node:http";
import { fail } from "./access.mjs";

export function localTarget(value) {
	let url;
	try {
		url = new URL(value);
	} catch {
		fail("INVALID_ARGUMENT");
	}
	if (
		url.protocol !== "http:" ||
		url.hostname !== "127.0.0.1" ||
		!url.port ||
		url.username ||
		url.password ||
		url.href.length > 2048 ||
		(!value.startsWith(url.origin + "/") && value !== url.origin)
	)
		fail("FORBIDDEN");
	return url;
}

export function target(value, allowed) {
	const url = localTarget(value);
	if (!allowed.includes(url.origin)) fail("FORBIDDEN");
	return url;
}

const forbidden =
	/^(?:authorization|proxy-authorization|cookie|set-cookie|set-cookie2|connection|proxy-connection|transfer-encoding|upgrade|keep-alive|te|trailer|content-length|host|referer)$/i;
function headersOf(entries) {
	return entries.filter(([key]) => !forbidden.test(key));
}

export function fetchLocal({ url, method, headers, postData }, allowed, signal) {
	const address = target(url, allowed);
	if (!["GET", "HEAD", "POST"].includes(method) || postData?.length > 1048576) fail("FORBIDDEN");
	const forward = Object.fromEntries(headersOf(Object.entries(headers)));
	return new Promise((resolve, reject) => {
		const client = request(
			address,
			{
				method,
				headers: forward,
				agent: false,
				signal: AbortSignal.any([signal, AbortSignal.timeout(10000)]),
			},
			(response) => {
				const chunks = [];
				let total = 0;
				response.on("error", reject);
				response.on("data", (data) => {
					total += data.length;
					if (total > 4 * 1024 * 1024) response.destroy(new Error("LIMIT"));
					else chunks.push(data);
				});
				response.on("end", () => {
					if (!response.complete || response.statusCode < 200) return reject();
					const responseHeaders = headersOf(Object.entries(response.headers)).map(([name, value]) => ({
						name,
						value: String(value),
					}));
					resolve({
						responseCode: response.statusCode,
						responseHeaders,
						body: Buffer.concat(chunks).toString("base64"),
					});
				});
			},
		);
		client.on("error", reject);
		client.end(postData);
	});
}
