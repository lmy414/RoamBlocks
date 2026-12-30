import { CloseIcon, createPortal, SearchIcon } from "@earendil-works/pi-roam/v1/web";
import { type KeyboardEvent, useLayoutEffect, useRef, useState } from "react";
import { ToneButton, ToneInput, ToneScope, toneClass } from "../shared/index.ts";
import { keyFor, matches, move, searchKey } from "./match.ts";
import styles from "./menus.module.css";

type Entry = { node: HTMLElement; label: string; group: string };
const blocked =
	"[hidden],[inert],[aria-hidden=true],[aria-disabled=true],[disabled],[data-disabled],[data-tone=danger]";

function entries(target: HTMLElement) {
	const headings: Entry[] = [];
	const rows: Entry[] = [];
	let group = "";
	for (const node of target.querySelectorAll<HTMLElement>(":scope > h3, :scope > ul > li")) {
		if (node.closest(blocked)) {
			if (node.tagName === "H3") group = "";
			continue;
		}
		if (node.tagName === "H3") {
			group = node.querySelector("button, a, [role]") ? "" : (node.textContent?.trim() ?? "");
			if (group) headings.push({ node, label: group, group: "" });
			continue;
		}
		if (!group) continue;
		const row = node.querySelector<HTMLElement>(":scope > :is(button,a,[data-iconless],[data-tone])");
		const control = row?.matches("button,a")
			? row
			: row?.querySelector<HTMLElement>("input,select,button,[role=switch],[role=combobox]");
		if (!row || !control || control.closest(blocked) || row.hasAttribute("data-text")) continue;
		// 仅取可见标签。跳过当前值、输入内容、说明、行尾的更多操作和折叠项。
		const section = row.querySelector("label") ?? row;
		const labelNode = section.querySelector(":scope > span:not(:has(svg))");
		const caption = labelNode?.querySelector(":scope > span:first-child") ?? labelNode ?? section;
		if (caption.closest(blocked) || caption.querySelector("[aria-hidden=true],[hidden],[inert]")) continue;
		const label = caption.textContent?.trim();
		if (label) rows.push({ node: control, label, group });
	}
	return { headings, rows };
}

export function SectionIndex({ target }: { target: HTMLElement }) {
	const [index, setIndex] = useState<{ headings: Entry[]; rows: Entry[] }>({ headings: [], rows: [] });
	const [selected, select] = useState<HTMLElement>();
	const [query, setQuery] = useState("");
	const [failed, setFailed] = useState(false);
	const restore = useRef<(() => void) | undefined>(undefined);
	const field = useRef<HTMLInputElement>(null);
	const nav = useRef<HTMLElement>(null);
	const searching = Boolean(query.trim());
	const shown = searching
		? [...index.headings, ...index.rows].filter(({ label, group }) => matches(`${group} ${label}`, query))
		: index.headings;
	const position = Math.max(
		0,
		shown.findIndex(({ node }) => node === selected),
	);

	useLayoutEffect(() => {
		const update = () => {
			try {
				setIndex(entries(target));
			} catch {
				setFailed(true);
			}
		};
		const observer = new MutationObserver(update);
		observer.observe(target, {
			childList: true,
			characterData: true,
			subtree: true,
			attributes: true,
			attributeFilter: ["hidden", "disabled", "inert", "data-disabled", "aria-disabled", "aria-hidden"],
		});
		update();
		return () => observer.disconnect();
	}, [target]);
	useLayoutEffect(() => () => restore.current?.(), []);
	useLayoutEffect(() => {
		if (field.current === document.activeElement) {
			nav.current?.querySelector("[aria-current]")?.scrollIntoView?.({ block: "nearest", inline: "nearest" });
		}
	});

	const host = target.parentElement;
	if (failed || !host || index.headings.length < 2) return null;
	function jump(node: HTMLElement) {
		if (!target.isConnected || !target.contains(node) || node.closest(blocked)) return;
		try {
			restore.current?.();
			if (node.tagName === "H3" && !node.hasAttribute("tabindex")) {
				node.tabIndex = -1;
				restore.current = () => {
					if (node.getAttribute("tabindex") === "-1") node.removeAttribute("tabindex");
					restore.current = undefined;
				};
			}
			node.focus({ preventScroll: true });
			node.scrollIntoView?.({ block: "start", inline: "nearest" });
			select(node);
		} catch {
			restore.current?.();
			setFailed(true);
		}
	}

	function change(value: string) {
		setQuery(value);
		select(undefined);
	}
	function onKeyDown(event: KeyboardEvent<HTMLInputElement>) {
		const key = searchKey(event.nativeEvent);
		if (event.defaultPrevented) return;
		if (key === "Escape" && query) change("");
		else if (key === "Enter" && shown[position]) jump(shown[position].node);
		else if ((key === "ArrowDown" || key === "ArrowUp") && shown.length) {
			select(shown[move(shown.length, position, key === "ArrowDown" ? 1 : -1)].node);
		} else return;
		event.preventDefault();
		event.stopPropagation();
	}

	return createPortal(
		<ToneScope className={styles.index} data-rb-settings-index="">
			<div className={styles.filter}>
				<SearchIcon aria-hidden="true" />
				<ToneInput
					ref={field}
					data-size="sm"
					aria-label="查找设置"
					placeholder="查找设置"
					title="↑ ↓ 切换，Enter 定位，Esc 清空"
					value={query}
					onKeyDown={onKeyDown}
					onChange={(event) => change(event.target.value)}
				/>
				{query && (
					<ToneButton
						size="sm"
						variant="ghost"
						aria-label="清空设置查找"
						onClick={() => {
							change("");
							field.current?.focus();
						}}
					>
						<CloseIcon aria-hidden="true" />
					</ToneButton>
				)}
			</div>
			<nav ref={nav} aria-label="设置分组">
				{shown.map(({ node, label, group }, i) => (
					<ToneButton
						key={keyFor(node)}
						className={toneClass("list-cell")}
						variant="ghost"
						size="sm"
						aria-current={node === selected || (searching && position === i) ? "location" : undefined}
						onClick={() => jump(node)}
					>
						<span>{label}</span>
						{group && <small>{group}</small>}
					</ToneButton>
				))}
				{!shown.length && <output>无匹配</output>}
			</nav>
		</ToneScope>,
		host,
	);
}
