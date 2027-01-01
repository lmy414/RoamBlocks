import { watch } from "node:fs";
import { append } from "./chat.mjs";
import { canWatchNode, revokeLocalNode } from "./operations.mjs";
import { rootsFor } from "./projects.mjs";
import { notify } from "./tasks.mjs";

// 目录事件只记项目、节点和次数。路径与文件名不进入回放表。
export class Watchers {
	constructor(service) {
		this.service = service;
		this.open = new Map();
		this.refresh();
	}
	refresh() {
		const { store } = this.service;
		const nodes = store.all("node", undefined, (n) => n.channel === "directory");
		for (const [id, entry] of this.open) {
			const n = nodes.find((n) => n.id === id);
			const project = store.get("project", entry.projectId, null);
			if (!n || project.grantVersion !== entry.grantVersion || !canWatchNode(this.service, project, n))
				this.stop(id);
		}
		for (const n of nodes) {
			if (this.open.has(n.id)) continue;
			const project = store.get("project", n.projectId, null);
			if (!canWatchNode(this.service, project, n)) continue;
			const entry = { projectId: n.projectId, grantVersion: project.grantVersion, handles: [] };
			this.open.set(n.id, entry);
			try {
				for (const root of rootsFor(this.service, n.projectId)) {
					const handle = watch(root, { persistent: false }, () => {
						if (entry.timer) return;
						entry.timer = setTimeout(() => {
							entry.timer = null;
							this.changed(n.id, entry);
						}, 50);
					});
					entry.handles.push(handle);
					handle.on("error", () => this.failure(n.id, entry));
				}
				if (!entry.handles.length) this.failure(n.id, entry);
			} catch {
				this.failure(n.id, entry);
			}
		}
	}
	failure(id, entry) {
		if (this.open.get(id) !== entry) return;
		this.stop(id);
		const { store } = this.service;
		store.transaction(() => {
			const n = store.get("node", id, entry.projectId);
			revokeLocalNode(store, id);
			store.update("node", n, { enabled: false });
			notify(store, n.projectId, "watch", n.id, "目录监听已停止，请核对授权");
		});
		this.service.publish();
	}
	changed(id, entry) {
		if (this.open.get(id) !== entry) return;
		const { store } = this.service;
		try {
			const n = store.get("node", id, entry.projectId);
			const project = store.get("project", n.projectId, null);
			if (
				n.channel !== "directory" ||
				project.grantVersion !== entry.grantVersion ||
				!canWatchNode(this.service, project, n)
			)
				return;
			rootsFor(this.service, n.projectId);
			store.transaction(() => {
				store.update("node", n, { lastAt: store.now(), count: n.count + 1 });
				const listener = store.all("session", n.projectId, (s) => s.role === "listener")[0];
				append(store, listener, "system", "授权目录发生变化");
			});
			this.service.publish();
		} catch {
			this.failure(id, entry);
		}
	}
	stop(id) {
		clearTimeout(this.open.get(id).timer);
		for (const h of this.open.get(id).handles) h.close();
		this.open.delete(id);
	}
	close() {
		for (const id of this.open.keys()) this.stop(id);
	}
}
