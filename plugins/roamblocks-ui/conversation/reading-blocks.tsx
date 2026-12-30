import { createPortal, DownloadIcon } from "@earendil-works/pi-roam/v1/web";
import { useLayoutEffect, useState } from "react";
import { ToneScope, toneClass } from "../shared/index.ts";
import { CopyIcon, canCopy, useActions } from "./actions.tsx";
import styles from "./conversation.module.css";
import { canDownload, downloadText } from "./download.ts";
import { tableCsv, tableMarkdown } from "./table.ts";

const rows = "[data-transcript] [data-transcript-scroller] > [data-selectable] > [data-row-key]";
const markdown = `${rows} > article:is([data-transcript-answer], [data-transcript-user]) [data-transcript-markdown]`;
const blocks = [
	`${rows} > article[data-transcript-user] > div:first-child`,
	`${rows} > article[data-transcript-user] [data-transcript-quoted]`,
	`${markdown} [data-code-snippet]`,
	`${markdown} [data-code-snippet] > span > button[data-copy-state]`,
	`${markdown} table`,
].join(", ");
const unavailable =
	"[inert], [hidden], [aria-hidden=true], [data-revealing], [data-truncated]:not([data-expanded]), details:not([open])";
const finished = 'article[data-transcript-answer="final"]:has(> [data-transcript-answer-foot])';
const unsafeCells =
	"table, details, [hidden], [inert], [data-transcript-images], img, picture, [aria-hidden=true]:not(svg)";
const codeSelector = ":scope > div[data-fade] > pre > code";
const copySelector = ":scope > span > button[data-copy-state]";

function currentCode(block: Element) {
	const code = block.querySelector(codeSelector);
	if (!block.closest(finished) || !block.matches('[data-variant="block"]') || !block.querySelector(copySelector))
		return null;
	if (!code || code.closest(unavailable) || code.querySelector("[hidden], [inert], [aria-hidden=true], img, details"))
		return null;
	return code;
}

function available(element: Element): boolean {
	if (!element.isConnected || !element.matches(blocks) || element.closest(unavailable)) return false;
	if (element.closest("[data-transcript-images]")) return false;
	if (element.matches("button[data-copy-state]")) {
		const block = element.closest("[data-code-snippet]");
		return block !== null && available(block);
	}
	if (!element.matches("table, [data-code-snippet]")) return true;
	if (element.closest("article[data-transcript-answer]") && !element.closest(finished)) return false;
	if (element.parentElement?.closest("table, [data-code-snippet], [data-transcript-quoted]")) return false;
	return !element.matches("table") || !element.querySelector(unsafeCells);
}

// 只撤销本次加入的类。流式更新时，Pi 可能在原节点上重新设置 className。
function decorate(element: Element, recipe: string, extra: string) {
	const classes = toneClass(recipe, extra)
		.split(/\s+/)
		.filter((name) => name && !element.classList.contains(name));
	const apply = () => {
		for (const name of classes) {
			if (!element.classList.contains(name)) element.classList.add(name);
		}
	};
	const observer = new MutationObserver(apply);
	apply();
	observer.observe(element, { attributes: true, attributeFilter: ["class"] });
	return () => {
		observer.disconnect();
		element.classList.remove(...classes);
	};
}

function readTable(table: HTMLTableElement) {
	if (!available(table) || !table.rows.length) {
		throw new Error("表格不可用");
	}
	const cells = Array.from(table.rows, (row) =>
		Array.from(row.cells, (cell) => cell.innerText ?? cell.textContent ?? ""),
	);
	const alignment = Array.from(table.rows[0].cells, (cell) => cell.dataset.align ?? cell.align);
	return { cells, alignment };
}

function TableActions({ table }: { table: HTMLTableElement }) {
	const { button, label, t } = useActions();
	const copy = canCopy();
	const download = canDownload();
	if (!copy && !download) return null;
	return (
		<ToneScope className={styles.tools} data-rb-table-tools="" role="group" aria-label={t("tableTools")}>
			<output aria-live="polite" aria-label={label} data-feedback={label} />
			{copy &&
				button("copy", t("copyTable"), <CopyIcon />, () => {
					const { cells, alignment } = readTable(table);
					return navigator.clipboard.writeText(tableMarkdown(cells, alignment));
				})}
			{download &&
				button("download", t("downloadTable"), <DownloadIcon aria-hidden />, () =>
					downloadText(tableCsv(readTable(table).cells), "table.csv", "text/csv"),
				)}
		</ToneScope>
	);
}

function CodeDownload({ block }: { block: Element }) {
	const { button, label, t } = useActions();
	if (!canDownload()) return null;
	function save() {
		const code = currentCode(block);
		if (!available(block) || !code?.textContent) {
			throw new Error("代码块不可用");
		}
		downloadText(code.textContent, "code.txt", "text/plain");
	}
	return (
		<ToneScope className={styles.codeTools} data-rb-code-tools="">
			<output aria-live="polite" aria-label={label} data-feedback={label} />
			{button("download", t("downloadCode"), <DownloadIcon aria-hidden />, save)}
		</ToneScope>
	);
}

function TableBlock({ table }: { table: HTMLTableElement }) {
	const [host] = useState(() => document.createElement("div"));
	useLayoutEffect(() => {
		// Elanor 的滚动层包住表格，操作行放在滚动层外，横向滚动时仍固定在右上方。
		const parent = table.parentElement;
		const wrapper = parent?.matches("div[data-fade]") && parent.children.length === 1 ? parent : table;
		const restore = decorate(table, "table", styles.table);
		const restoreWrap = wrapper === table ? undefined : decorate(wrapper, "table-wrap", styles.wrap);
		wrapper.before(host);
		return () => {
			host.remove();
			restoreWrap?.();
			restore();
		};
	}, [host, table]);
	return createPortal(<TableActions table={table} />, host);
}

function CodeBlock({ block }: { block: Element }) {
	const [host] = useState(() => document.createElement("div"));
	useLayoutEffect(() => {
		const restore = decorate(block, "code-block", styles.code);
		const sync = () => {
			if (currentCode(block) && canDownload()) {
				if (!host.parentElement) block.append(host);
			} else if (host.parentElement) host.remove();
		};
		sync();
		const observer = new MutationObserver(sync);
		observer.observe(block, {
			childList: true,
			subtree: true,
			attributes: true,
			attributeFilter: ["hidden", "inert", "aria-hidden", "data-variant", "data-fade"],
		});
		return () => {
			observer.disconnect();
			host.remove();
			restore();
		};
	}, [block, host]);
	return createPortal(<CodeDownload block={block} />, host);
}

function ReadingBlock({ element }: { element: Element }) {
	useLayoutEffect(() => {
		if (element instanceof HTMLTableElement || element.hasAttribute("data-code-snippet")) return;
		if (element.hasAttribute("data-copy-state")) return decorate(element, "btn", styles.nativeCopy);
		if (element.hasAttribute("data-transcript-quoted")) return decorate(element, "list-cell", styles.quoted);
		return decorate(element, "list-cell", styles.bubble);
	}, [element]);
	if (element instanceof HTMLTableElement) return <TableBlock table={element} />;
	return element.hasAttribute("data-code-snippet") ? <CodeBlock block={element} /> : null;
}

export function ReadingBlocks() {
	const [items, setItems] = useState<Map<Element, number>>(() => new Map());
	useLayoutEffect(() => {
		const mounted = new Map<Element, number>();
		let next = 0;
		function add(node: Element) {
			if (mounted.has(node) || !available(node)) return;
			mounted.set(node, ++next);
		}
		function scan(node: Element) {
			add(node);
			node.querySelectorAll(blocks).forEach(add);
		}
		scan(document.documentElement);
		setItems(new Map(mounted));
		const observer = new MutationObserver((changes) => {
			const previous = next;
			const count = mounted.size;
			let removed = false;
			for (const change of changes) {
				for (const node of change.addedNodes) {
					if (node instanceof Element) scan(node);
				}
				if (!(change.target instanceof Element)) continue;
				if (change.removedNodes.length || change.type === "attributes") removed = true;
				if (change.type === "attributes") scan(change.target);
				const table = change.target.closest("table");
				if (table) {
					if (available(table)) add(table);
					else mounted.delete(table);
				}
				const foot = Array.from(change.addedNodes).some(
					(node) => node instanceof Element && node.matches("[data-transcript-answer-foot]"),
				);
				if (foot) scan(change.target);
			}
			if (removed) {
				for (const node of mounted.keys()) {
					if (!available(node)) mounted.delete(node);
				}
			}
			if (count !== mounted.size || previous !== next) setItems(new Map(mounted));
		});
		observer.observe(document.documentElement, {
			childList: true,
			subtree: true,
			attributes: true,
			attributeFilter: [
				"hidden",
				"inert",
				"aria-hidden",
				"data-revealing",
				"data-truncated",
				"data-expanded",
				"data-transcript-answer",
				"open",
			],
		});
		return () => observer.disconnect();
	}, []);
	return Array.from(items, ([element, key]) => <ReadingBlock key={key} element={element} />);
}
