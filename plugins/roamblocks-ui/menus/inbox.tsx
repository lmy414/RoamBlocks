import {
	ArrowDownwardIcon,
	ArrowUpwardIcon,
	CloseIcon,
	createPortal,
	SearchIcon,
} from "@earendil-works/pi-roam/v1/web";
import { type KeyboardEvent, useLayoutEffect, useRef, useState } from "react";
import { ToneButton, ToneInput, ToneScope } from "../shared/index.ts";
import { matches, move, searchKey } from "./match.ts";
import styles from "./menus.module.css";

type Row = { button: HTMLButtonElement; text: string };

function loadedRows(list: HTMLElement): Row[] {
	const rows = list.querySelectorAll<HTMLButtonElement>(
		":scope > ul > [data-coding-inbox-item] button[data-coding-inbox-row]",
	);
	return [...rows]
		.filter(
			(button) =>
				!button.closest("[hidden],[aria-hidden=true],[inert],[data-disabled],[aria-disabled=true],:disabled"),
		)
		.map((button) => {
			const item = button.closest("[data-coding-inbox-item]");
			const title = item?.querySelector("[data-coding-inbox-title]")?.textContent ?? "";
			const source = item?.querySelector("[data-coding-inbox-subtitle]")?.textContent ?? "";
			return { button, text: `${title} ${source} ${button.textContent ?? ""}` };
		});
}

export function InboxFind({ list }: { list: HTMLElement }) {
	const input = useRef<HTMLInputElement>(null);
	const [rows, setRows] = useState<Row[]>([]);
	const [query, setQuery] = useState("");
	const [selected, select] = useState<HTMLButtonElement>();
	const [failed, setFailed] = useState(false);
	const hits = query.trim() ? rows.filter((row) => matches(row.text, query)) : [];
	const position = Math.max(
		0,
		hits.findIndex((row) => row.button === selected),
	);
	const current = hits[position]?.button;

	useLayoutEffect(() => {
		const update = () => {
			try {
				setRows(loadedRows(list));
			} catch {
				setFailed(true);
			}
		};
		const observer = new MutationObserver((records) => {
			// 排除查找栏自身的计数变化。分页、撤销和刷新以当前列表为准。
			if (records.some(({ target }) => !input.current?.closest("[data-rb-inbox-find]")?.contains(target))) update();
		});
		update();
		observer.observe(list, {
			childList: true,
			characterData: true,
			subtree: true,
			attributes: true,
			attributeFilter: ["disabled", "data-disabled", "aria-disabled", "hidden", "aria-hidden", "inert"],
		});
		return () => observer.disconnect();
	}, [list]);

	useLayoutEffect(() => {
		if (!current || failed) return;
		if (current.hasAttribute("data-rb-inbox-hit")) return;
		current.dataset.rbInboxHit = "";
		return () => {
			if (current.dataset.rbInboxHit === "") delete current.dataset.rbInboxHit;
		};
	}, [current, failed]);

	if (failed || !rows.length) return null;

	function clear() {
		setQuery("");
		select(undefined);
		input.current?.focus();
	}

	function locate(step: number) {
		if (!hits.length) return;
		const row = hits[move(hits.length, position, step)]?.button;
		if (!row || !list.contains(row) || row.disabled) return;
		try {
			select(row);
			if (step === 0) row.focus({ preventScroll: true });
			row.scrollIntoView?.({ block: "nearest", inline: "nearest" });
		} catch {
			setFailed(true);
		}
	}

	function onKeyDown(event: KeyboardEvent<HTMLInputElement>) {
		if (event.defaultPrevented) return;
		const key = searchKey(event.nativeEvent);
		if (key === "Escape" && query) clear();
		else if (key === "Enter" && current) locate(0);
		else if (key === "ArrowUp" && current) locate(-1);
		else if (key === "ArrowDown" && current) locate(1);
		else return;
		event.preventDefault();
		event.stopPropagation();
	}

	return createPortal(
		<ToneScope className={styles.find} data-rb-inbox-find="">
			<SearchIcon aria-hidden="true" />
			<ToneInput
				ref={input}
				aria-label="查找已加载的请求"
				placeholder="查找已加载的请求"
				title="↑ ↓ 切换结果，Enter 定位，Esc 清空"
				data-size="sm"
				value={query}
				onKeyDown={onKeyDown}
				onChange={(event) => {
					setQuery(event.target.value);
					select(undefined);
				}}
			/>
			{query && (
				<>
					<output aria-live="polite">{current ? `${position + 1} / ${hits.length}` : "无匹配"}</output>
					<ToneButton
						size="sm"
						variant="ghost"
						aria-label="上一个匹配"
						title="上一个匹配"
						disabled={hits.length < 2}
						onClick={() => locate(-1)}
					>
						<ArrowUpwardIcon aria-hidden="true" />
					</ToneButton>
					<ToneButton
						size="sm"
						variant="ghost"
						aria-label="下一个匹配"
						title="下一个匹配"
						disabled={hits.length < 2}
						onClick={() => locate(1)}
					>
						<ArrowDownwardIcon aria-hidden="true" />
					</ToneButton>
					<ToneButton size="sm" variant="ghost" aria-label="清空查找" title="清空查找" onClick={clear}>
						<CloseIcon aria-hidden="true" />
					</ToneButton>
				</>
			)}
		</ToneScope>,
		list,
	);
}
