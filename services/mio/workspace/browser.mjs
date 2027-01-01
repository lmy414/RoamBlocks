import { randomUUID } from "node:crypto";
import { isAbsolute } from "node:path";
import { chromium } from "./cdp.mjs";
import { fetchLocal, localTarget, target } from "./network.mjs";
import { fail } from "./access.mjs";

const retention = 120000;
function tabInfo(tab) {
	const { id, seq, url, width, height } = tab;
	return { id, seq, url, width, height };
}

async function dispatch(tab, input) {
	const { type, x, y, modifiers = 0 } = input;
	if (x >= tab.width || y >= tab.height) fail("INVALID_ARGUMENT");
	if (type === "composition") {
		const { text, start, end } = input;
		if (end > text.length || start > end || !text.isWellFormed()) fail("INVALID_ARGUMENT");
		await tab.send("Input.imeSetComposition", { text, selectionStart: start, selectionEnd: end });
	} else if (type === "commit") {
		if (!input.text.isWellFormed()) fail("INVALID_ARGUMENT");
		await tab.send("Input.insertText", { text: input.text });
	} else if (type === "keyDown" || type === "keyUp") {
		const { key, code, keyCode, text } = input;
		await tab.send("Input.dispatchKeyEvent", {
			type: type === "keyDown" && !text ? "rawKeyDown" : type,
			key,
			code,
			windowsVirtualKeyCode: keyCode,
			text,
			modifiers,
		});
	} else if (type === "wheel") {
		await tab.send("Input.dispatchMouseEvent", {
			type: "mouseWheel",
			x,
			y,
			modifiers,
			deltaX: input.deltaX,
			deltaY: input.deltaY,
		});
	} else {
		const button = input.button ?? (type === "move" ? "none" : "left");
		const buttons = input.buttons ?? (type === "down" ? { left: 1, right: 2, middle: 4 }[button] : 0);
		if (buttons === undefined || (type !== "move" && button === "none")) fail("INVALID_ARGUMENT");
		await tab.send("Input.dispatchMouseEvent", {
			type: { move: "mouseMoved", down: "mousePressed", up: "mouseReleased" }[type],
			x,
			y,
			button,
			buttons,
			modifiers,
			clickCount: input.clickCount ?? (type === "move" ? 0 : 1),
		});
	}
}

async function navigate(tab, params) {
	if ((params.action === "goto") !== (params.url !== undefined)) fail("INVALID_ARGUMENT");
	if (params.action === "reload") {
		await tab.send("Page.reload", { ignoreCache: true });
		return;
	}
	if (params.action === "goto") {
		const url = target(params.url, tab.origins).href;
		const committed = Promise.withResolvers();
		tab.committed = committed.resolve;
		const result = await tab.send("Page.navigate", { url });
		if (result.errorText || result.isDownload) fail("UNAVAILABLE");
		if (!result.loaderId) return;
		const timer = setTimeout(() => committed.resolve(false), 10000);
		const loaded = await committed.promise;
		clearTimeout(timer);
		tab.committed = undefined;
		if (!loaded) fail("UNAVAILABLE");
		return;
	}
	const { currentIndex, entries } = await tab.send("Page.getNavigationHistory");
	const entry = entries[currentIndex + (params.action === "back" ? -1 : 1)];
	if (!entry || entry.url === "about:blank") fail("CONFLICT");
	target(entry.url, tab.origins);
	await tab.send("Page.navigateToHistoryEntry", { entryId: entry.id });
	tab.url = entry.url;
}

async function resize(tab, { width, height }) {
	await tab.send("Emulation.setDeviceMetricsOverride", {
		width,
		height,
		deviceScaleFactor: 1,
		mobile: false,
	});
	Object.assign(tab, { width, height });
}

export function createBrowsers(config, blocked) {
	const tabs = new Map();
	const origins = new Map();
	for (const [projectId, items] of Object.entries(config?.origins ?? {})) {
		if (
			!Array.isArray(items) ||
			!items.length ||
			items.some(
				(origin) =>
					target(origin, items).origin !== origin ||
					[...origins.values()].some((list) => list.includes(origin)),
			)
		)
			fail("FORBIDDEN");
		origins.set(projectId, [...items]);
	}
	function get(id, context) {
		const tab = tabs.get(id);
		if (!tab || tab.projectId !== context.projectId) fail("NOT_FOUND");
		if (!tab.ready) fail("CONFLICT");
		return tab;
	}
	function expire(tab) {
		clearTimeout(tab.timer);
		tab.timer = setTimeout(() => void dispose(tab).catch(() => {}), retention);
		tab.timer.unref();
	}
	function dispose(tab) {
		if (tab.closing) return tab.closing;
		tabs.delete(tab.id);
		tab.committed?.(false);
		clearTimeout(tab.timer);
		tab.detach?.();
		tab.controller.abort();
		tab.closing = tab.process.close();
		return tab.closing;
	}
	async function intercept(tab, params) {
		const { requestId, request } = params;
		try {
			if (blocked?.has(localTarget(request.url).origin)) fail("FORBIDDEN");
			const permit = await fetchLocal(request, tab.origins, tab.controller.signal);
			await tab.send("Fetch.fulfillRequest", { requestId, ...permit });
		} catch {
			await tab.send("Fetch.failRequest", { requestId, errorReason: "BlockedByClient" });
		}
	}
	function event(tab, { method, params, sessionId }) {
		if (!tabs.has(tab.id)) return;
		const send = (name, data) => void tab.send(name, data).catch(() => {});
		if (
			method === "Target.targetCreated" &&
			params.targetInfo.type === "page" &&
			params.targetInfo.targetId !== tab.targetId
		) {
			void tab.process.send("Target.closeTarget", { targetId: params.targetInfo.targetId }).catch(() => {});
		}
		if (sessionId !== tab.sessionId) return;
		if (method === "Fetch.requestPaused") void intercept(tab, params).catch(() => {});
		if (method === "Page.javascriptDialogOpening") send("Page.handleJavaScriptDialog", { accept: false });
		if (method === "Page.frameNavigated" && !params.frame.parentId) {
			const url = params.frame.url;
			tab.mainFrame = params.frame.id;
			tab.committed?.(true);
			try {
				tab.url = target(url, tab.origins).href;
			} catch {
				if (url !== "about:blank") void dispose(tab).catch(() => {});
			}
		}
		if (method === "Page.navigatedWithinDocument" && params.frameId === tab.mainFrame) {
			try {
				tab.url = target(params.url, tab.origins).href;
			} catch {}
		}
		if (method === "Page.screencastFrame") {
			const ack = () => send("Page.screencastFrameAck", { sessionId: params.sessionId });
			if (!tab.frame || params.data.length > 4190000) return ack();
			tab.frame({ ...tabInfo(tab), seq: ++tab.seq, type: "frame", format: "jpeg", data: params.data }, ack);
		}
	}
	async function open(params, context) {
		const { projectId } = context;
		const fixed = origins.get(projectId);
		const confirming = params.confirmOrigin === true && blocked && context.desktopProject;
		if ((!fixed && !confirming) || typeof config?.executable !== "string" || !isAbsolute(config.executable))
			fail("UNAVAILABLE");
		const requested = localTarget(params.url);
		if (blocked?.has(requested.origin)) fail("FORBIDDEN");
		let allowed = fixed?.filter((origin) => !blocked?.has(origin));
		if (confirming) {
			if ([...origins].some(([id, list]) => id !== projectId && list.includes(requested.origin)) ||
				[...tabs.values()].some((tab) => tab.projectId !== projectId && tab.origins.includes(requested.origin)))
				fail("FORBIDDEN");
			allowed = [requested.origin];
		}
		const url = target(params.url, allowed).href;
		if (tabs.size >= 8) fail("LIMIT");
		const tab = {
			projectId,
			origins: allowed,
			id: randomUUID(),
			seq: 0,
			url,
			controller: new AbortController(),
		};
		const proc = chromium(
			config.executable,
			(msg) => event(tab, msg),
			() => void dispose(tab).catch(() => {}),
		);
		tab.process = proc;
		tabs.set(tab.id, tab);
		expire(tab);
		const cancel = () => void dispose(tab).catch(() => {});
		context.signal.addEventListener("abort", cancel, { once: true });
		try {
			const { targetInfos } = await proc.send("Target.getTargets");
			const page = targetInfos.find((item) => item.type === "page" && item.url === "about:blank");
			if (!page) fail("UNAVAILABLE");
			tab.targetId = page.targetId;
			const { sessionId } = await proc.send("Target.attachToTarget", {
				targetId: tab.targetId,
				flatten: true,
			});
			tab.sessionId = sessionId;
			tab.send = (name, data) => proc.send(name, data, sessionId);
			await proc.send("Target.setDiscoverTargets", { discover: true });
			await proc.send("Browser.setDownloadBehavior", { behavior: "deny" });
			await tab.send("Page.enable");
			await tab.send("Network.setBypassServiceWorker", { bypass: true });
			await tab.send("Fetch.enable", { patterns: [{ urlPattern: "*" }] });
			await resize(tab, params);
			await navigate(tab, { action: "goto", url });
			if (!tabs.has(tab.id) || context.signal.aborted) fail("CANCELLED");
			tab.ready = true;
			return tabInfo(tab);
		} catch (error) {
			await dispose(tab);
			if (error.code === "UNAVAILABLE") fail("UNAVAILABLE");
			throw error;
		} finally {
			context.signal.removeEventListener("abort", cancel);
		}
	}
	async function call(action, params, context) {
		if (action === "list")
			return [...tabs.values()].filter((t) => t.projectId === context.projectId && t.ready).map(tabInfo);
		if (action === "open") return open(params, context);
		const tab = get(params.id, context);
		if (action === "close") {
			tab.notify?.();
			await dispose(tab);
			return { ok: true };
		}
		if (tab.busy) fail("CONFLICT");
		tab.busy = true;
		try {
			if (action === "navigate") await navigate(tab, params);
			if (action === "input") await dispatch(tab, params.input);
			if (action === "resize") await resize(tab, params);
			if (!tabs.has(tab.id) || context.signal.aborted) fail("CANCELLED");
			return action === "input" ? { ok: true } : tabInfo(tab);
		} finally {
			tab.busy = false;
		}
	}
	async function subscribe({ id }, context, send) {
		const tab = get(id, context);
		if (tab.detach) fail("CONFLICT");
		let pending;
		let active = true;
		let busy = false;
		function detach() {
			if (!active) return;
			active = false;
			context.signal.removeEventListener("abort", detach);
			tab.frame = tab.detach = tab.notify = undefined;
			pending?.ack();
			pending = undefined;
			if (tabs.has(id)) {
				expire(tab);
				void tab.send("Page.stopScreencast").catch(() => {});
			}
		}
		async function deliver() {
			if (busy) return;
			busy = true;
			try {
				while (active && pending) {
					const current = pending;
					pending = undefined;
					try {
						await send(current.frame);
					} finally {
						current.ack();
					}
				}
			} catch {
				detach();
			} finally {
				busy = false;
			}
		}
		tab.frame = (frame, ack) => {
			pending?.ack();
			pending = { frame, ack };
			void deliver();
		};
		tab.notify = () => {
			if (!busy && active)
				void Promise.resolve()
					.then(() => send({ type: "closed", id, seq: ++tab.seq }))
					.catch(() => {});
		};
		tab.detach = detach;
		clearTimeout(tab.timer);
		context.signal.addEventListener("abort", detach, { once: true });
		try {
			await tab.send("Page.startScreencast", {
				format: "jpeg",
				quality: 78,
				maxWidth: 1920,
				maxHeight: 1080,
				everyNthFrame: 1,
			});
			if (!active) fail("CANCELLED");
			return detach;
		} catch (error) {
			detach();
			throw error;
		}
	}
	return {
		call,
		subscribe,
		revoke: (projectId) =>
			Promise.all(
				[...tabs.values()].filter((t) => projectId === undefined || t.projectId === projectId).map(dispose),
			),
	};
}
