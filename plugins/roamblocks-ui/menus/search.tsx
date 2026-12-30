import { ArrowBackIcon, CheckIcon, CloseIcon, createPortal } from "@earendil-works/pi-roam/v1/web";
import { useCallback, useLayoutEffect, useState } from "react";
import { ToneButton, ToneScope } from "../shared/index.ts";
import styles from "./menus.module.css";

const pageChip = '[data-command-chip="page"]';
const chosen =
	"[data-providers-model]:is([aria-selected=true],[data-selected],[data-checked],:has([data-providers-check])):not([data-disabled],[disabled],[aria-disabled=true],[hidden],[inert],[aria-hidden=true])";

function canEdit(field: HTMLInputElement) {
	return field.isConnected && !field.disabled && !field.readOnly && !field.closest("[hidden],[inert]");
}

// 清空沿用 Pi 命令面板的输入事件，让原生排序、补全和高亮同步更新。
function clear(field: HTMLInputElement) {
	if (!canEdit(field) || !field.value) return;
	const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")?.set;
	if (!setter) return;
	setter.call(field, "");
	field.dispatchEvent(new InputEvent("input", { bubbles: true, inputType: "insertText", data: "" }));
	field.focus({ preventScroll: true });
}

export function SearchTools({ target, model }: { target: HTMLElement; model: boolean }) {
	const [state, setState] = useState<{ field: HTMLInputElement; back: boolean; clear: boolean; locate: boolean }>();
	const [failed, setFailed] = useState(false);

	const back = useCallback(() => {
		try {
			const chip = [...target.querySelectorAll<HTMLButtonElement>(pageChip)].at(-1);
			if (!chip || chip.disabled || !chip.isConnected || chip.closest("[inert],[hidden]")) return false;
			chip.click();
			return true;
		} catch {
			setFailed(true);
			return false;
		}
	}, [target]);

	const locate = useCallback(
		(field: HTMLInputElement) => {
			try {
				const row = target.querySelector<HTMLElement>(chosen);
				if (!row || !canEdit(field) || !target.contains(field) || row.closest("[hidden],[inert]")) return false;
				field.focus({ preventScroll: true });
				row.scrollIntoView?.({ block: "nearest", inline: "nearest" });
				return true;
			} catch {
				setFailed(true);
				return false;
			}
		},
		[target],
	);

	useLayoutEffect(() => {
		let composing = false;
		const update = () => {
			try {
				const field = target.querySelector<HTMLInputElement>(model ? "input[data-providers-search]" : "input");
				if (!field || !canEdit(field) || composing) return setState(undefined);
				const next = {
					field,
					back: !model && Boolean(target.querySelector(`${pageChip}:enabled`)),
					clear: Boolean(field.value),
					locate: model && Boolean(target.querySelector(chosen)),
				};
				setState((old) =>
					old?.field === field && old.back === next.back && old.clear === next.clear && old.locate === next.locate
						? old
						: next,
				);
			} catch {
				setFailed(true);
			}
		};
		const start = () => {
			composing = true;
			update();
		};
		const end = () => {
			composing = false;
			update();
		};
		const onKey = (event: KeyboardEvent) => {
			if (composing || event.defaultPrevented || event.isComposing || event.keyCode === 229 || event.repeat) return;
			if (!(event.target instanceof HTMLInputElement) || !canEdit(event.target)) return;
			if (event.key !== "ArrowUp" || !event.altKey || event.shiftKey || event.metaKey || event.ctrlKey) return;
			if (model ? locate(event.target) : back()) {
				event.preventDefault();
				event.stopPropagation();
			}
		};
		const observer = new MutationObserver(update);
		observer.observe(target, {
			childList: true,
			subtree: true,
			attributes: true,
			attributeFilter: [
				"value",
				"disabled",
				"readonly",
				"aria-selected",
				"data-selected",
				"data-checked",
				"data-disabled",
				"aria-disabled",
				"aria-hidden",
				"hidden",
				"inert",
			],
		});
		target.addEventListener("input", update);
		target.addEventListener("compositionstart", start);
		target.addEventListener("compositionend", end);
		target.addEventListener("keydown", onKey);
		update();
		return () => {
			observer.disconnect();
			target.removeEventListener("input", update);
			target.removeEventListener("compositionstart", start);
			target.removeEventListener("compositionend", end);
			target.removeEventListener("keydown", onKey);
		};
	}, [target, model, back, locate]);

	if (failed || !state || !(state.back || state.clear || state.locate)) return null;
	const { field } = state;
	const host = model ? field.parentElement : target;
	if (!host || !target.contains(field)) return null;

	return createPortal(
		<ToneScope
			className={styles.back}
			data-rb-search-back={state.back ? "" : undefined}
			data-rb-model-tools={model ? "" : undefined}
			data-rb-search-tools=""
		>
			{state.back && (
				<ToneButton
					data-rb-search-return=""
					aria-label="返回上一级"
					aria-keyshortcuts="Alt+ArrowUp"
					title="返回上一级 · Alt+↑"
					variant="ghost"
					size="sm"
					tabIndex={-1}
					onClick={back}
				>
					<ArrowBackIcon aria-hidden="true" />
				</ToneButton>
			)}
			{state.locate && (
				<ToneButton
					aria-label="定位当前模型"
					title="定位当前模型 · Alt+↑"
					aria-keyshortcuts="Alt+ArrowUp"
					variant="ghost"
					size="sm"
					tabIndex={-1}
					onMouseDown={(event) => event.preventDefault()}
					onClick={() => locate(field)}
				>
					<CheckIcon aria-hidden="true" />
				</ToneButton>
			)}
			{state.clear && (
				<ToneButton
					aria-label={model ? "清空模型筛选" : "清空搜索"}
					title={model ? "清空模型筛选" : "清空搜索"}
					variant="ghost"
					size="sm"
					tabIndex={-1}
					onMouseDown={(event) => event.preventDefault()}
					onClick={() => {
						try {
							clear(field);
						} catch {
							setFailed(true);
						}
					}}
				>
					<CloseIcon aria-hidden="true" />
				</ToneButton>
			)}
		</ToneScope>,
		host,
	);
}
