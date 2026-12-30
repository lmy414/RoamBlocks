import { messages } from "@earendil-works/pi-roam/v1/coding";
import { useMessages } from "@earendil-works/pi-roam/v1/web";
import { useLayoutEffect } from "react";
import { toneClass } from "../shared/index.ts";
import styles from "./start.module.css";

const menu = "[data-command-menu]";
const groupSelector = "[data-command-group]";
const picker = "[data-coding-start-composer] [data-coding-where]";

function changed(record: MutationRecord) {
	// React 复用分组时会直接改标题的 Text.nodeValue。结果行内的文本与图标无需触发扫描。
	if (record.type === "characterData") {
		const heading = record.target.parentElement;
		return Boolean(heading?.parentElement?.matches(groupSelector) && heading.closest(menu));
	}
	if (record.type === "attributes") {
		const node = record.target;
		return (
			node instanceof Element &&
			Boolean(node.closest(menu)) &&
			(node.matches(groupSelector) || Boolean(node.parentElement?.matches(groupSelector)))
		);
	}
	if (record.target instanceof Element && record.target.closest(menu)) return true;
	return [...record.addedNodes, ...record.removedNodes].some(
		(node) =>
			node instanceof Element &&
			(node.matches(menu) || node.querySelector(menu) || node.matches(picker) || node.querySelector(picker)),
	);
}

// Pi 的项目页和其他命令共用一个弹层。按当前语言和分组的可访问名称识别位置页。
function parts(title: string) {
	const visible = new Map<Element, string>();
	if (!document.querySelector(picker)) return visible;
	for (const group of document.querySelectorAll(`${menu} ${groupSelector}`)) {
		const label = group.getAttribute("aria-labelledby");
		if (!label) continue;
		const heading = [...group.children].find((node) => node.id === label);
		if (!heading || heading.textContent !== title) continue;
		const rows = [...group.querySelectorAll(":scope > [data-command-row]")].filter((row) =>
			row.querySelector(":scope > [data-command-hint]"),
		);
		if (!rows.length) continue;
		visible.set(heading, toneClass("empty-state-title", styles.projectTitle));
		for (const row of rows) visible.set(row, toneClass("list-cell", styles.projectRow));
	}
	return visible;
}

export function useProjectMenu() {
	const { t } = useMessages(messages);
	const title = t("whereTitle");
	useLayoutEffect(() => {
		const added = new Map<Element, string[]>();
		function sync() {
			const current = parts(title);
			for (const [node, classes] of added) {
				if (current.has(node)) continue;
				node.classList.remove(...classes);
				added.delete(node);
			}
			for (const [node, classes] of current) {
				if (added.has(node)) continue;
				const missing = classes.split(/\s+/).filter((name) => name && !node.classList.contains(name));
				added.set(node, missing);
				node.classList.add(...missing);
			}
		}
		function cleanup() {
			observer.disconnect();
			for (const [node, classes] of added) node.classList.remove(...classes);
			added.clear();
		}
		const observer = new MutationObserver((records) => {
			try {
				if (records.some(changed)) sync();
			} catch {
				cleanup();
			}
		});
		try {
			observer.observe(document.body, {
				subtree: true,
				childList: true,
				characterData: true,
				attributes: true,
				attributeFilter: ["aria-labelledby", "id"],
			});
			sync();
		} catch (error) {
			cleanup();
			throw error;
		}
		return cleanup;
	}, [title]);
}
