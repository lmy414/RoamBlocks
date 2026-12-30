import {
	CheckIcon,
	ErrorLine,
	KeyboardArrowDownIcon,
	Menu,
	PickRow,
	useAction,
	useNarrowViewport,
	usePopup,
} from "@earendil-works/pi-roam/v1/web";
import type { PreferenceChoiceProps } from "@earendil-works/pi-roam/v1/web/preferences";
import { Component, type ReactNode, useId, useLayoutEffect, useRef, useState, useSyncExternalStore } from "react";
import { toneClass } from "../shared/index.ts";
import styles from "./preference.module.css";
import { canPick, pickValues } from "./preference-values.ts";

type Value = string | number;
type Props = PreferenceChoiceProps<Value>;
type Choice = Props & { pick: (value: Value) => void };

function watchPointer(update: () => void) {
	const pointer = matchMedia("(pointer: fine)");
	pointer.addEventListener("change", update);
	return () => pointer.removeEventListener("change", update);
}

function DesktopChoice({ label, description, data, value, options, placeholder, pick }: Choice) {
	const popup = usePopup();
	const id = useId();
	const current = options.find((option) => option.value === value);
	const shown = current?.label ?? placeholder ?? "";
	const disabled = options.length === 0;
	return (
		<li className={toneClass("list-cell", styles.row)} data-rb-preference-row="">
			<Menu.Root popup={popup}>
				<Menu.Trigger
					disabled={disabled}
					render={
						<button
							type="button"
							data-iconless=""
							{...data}
							data-rb-preference-choice=""
							className={styles.trigger}
							aria-labelledby={`${id}-label ${id}-value`}
							aria-describedby={description ? `${id}-description` : undefined}
						/>
					}
				>
					<span className={styles.text}>
						<span id={`${id}-label`}>{label}</span>
						{description && (
							<span className={styles.description} id={`${id}-description`}>
								{description}
							</span>
						)}
					</span>
					<span className={toneClass("select-trigger", styles.value)} data-rb-preference-value="">
						<span id={`${id}-value`} title={shown}>
							{shown}
						</span>
						{!disabled && <KeyboardArrowDownIcon aria-hidden="true" />}
					</span>
				</Menu.Trigger>
				{!disabled && (
					<Menu.Portal>
						<Menu.Positioner align="end" sideOffset={7}>
							<Menu.Popup
								aria-label={label}
								className={toneClass("select-content", styles.menu)}
								data-rb-preference-menu=""
							>
								{options.map((option) => (
									<Menu.Item
										key={`${typeof option.value}:${option.value}`}
										role="menuitemradio"
										aria-checked={option.value === value}
										data-pick-option={String(option.value)}
										data-rb-preference-option=""
										className={toneClass("select-item", styles.option)}
										endAdornment={option.value === value ? <CheckIcon aria-hidden="true" /> : undefined}
										closeOnClick
										onClick={() => pick(option.value)}
									>
										{option.label}
									</Menu.Item>
								))}
							</Menu.Popup>
						</Menu.Positioner>
					</Menu.Portal>
				)}
			</Menu.Root>
		</li>
	);
}

// PickRow 的值是文本。仅在菜单的边界转换，写回前从本次提供的选项取原值。
function NativeChoice({ label, description, data, value, options, placeholder, pick }: Choice) {
	const { offered, current, originals } = pickValues(options, value);
	function choose(text: string) {
		const next = originals.get(text);
		if (next !== undefined) pick(next);
	}
	return (
		<PickRow
			data={data}
			label={label}
			description={description}
			{...(placeholder === undefined ? {} : { placeholder })}
			options={offered}
			value={current}
			onPick={offered.length ? choose : undefined}
		/>
	);
}

class ChoiceGuard extends Component<{ children: ReactNode; fallback: ReactNode }, { failed: boolean }> {
	state = { failed: false };

	static getDerivedStateFromError() {
		return { failed: true };
	}

	render() {
		return this.state.failed ? this.props.fallback : this.props.children;
	}
}

function ChoiceView(props: Choice) {
	const narrow = useNarrowViewport();
	const fine = useSyncExternalStore(watchPointer, () => matchMedia("(pointer: fine)").matches);
	return narrow || !fine ? <NativeChoice {...props} /> : <DesktopChoice {...props} />;
}

export function PreferenceRow(props: Props) {
	const action = useAction();
	const latest = useRef<{ value: Value } | undefined>(undefined);
	const [failure, setFailure] = useState<string>();
	useLayoutEffect(
		() => () => {
			latest.current = undefined;
		},
		[],
	);

	async function pick(value: Value) {
		const current = latest.current ? latest.current.value : props.value;
		if (!canPick(props.options, current, value)) return;
		// 两次点击可能在 pending 更新前到达。以本次操作的身份判断是否仍是最新请求。
		const request = { value };
		latest.current = request;
		setFailure(undefined);
		const saved = await action.overlap((ctx) => props.onPick(value, ctx));
		if (latest.current !== request) return;
		latest.current = undefined;
		if (saved.kind === "failed") setFailure(saved.error);
	}

	const choice = { ...props, pick };
	return (
		<>
			<ChoiceGuard fallback={<NativeChoice {...choice} />}>
				<ChoiceView {...choice} />
			</ChoiceGuard>
			{failure !== undefined && (
				<li data-rb-preference-error="" className={styles.failure}>
					<ErrorLine text={failure} />
				</li>
			)}
		</>
	);
}
