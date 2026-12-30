import { ChevronRightIcon, useNarrowViewport } from "@earendil-works/pi-roam/v1/web";
import { useLayoutEffect, useRef } from "react";
import { watchNames } from "./contacts.ts";
import { Guard } from "./guard.tsx";
import { labels, useContactsLayout, useTreeOpen, variants } from "./layout.ts";
import styles from "./rail.module.css";
import "./contacts.module.css";

export function TreeToggle() {
	return (
		<Guard fallback={null}>
			<TreeHeader />
		</Guard>
	);
}

function TreeHeader() {
	const [open, setOpen] = useTreeOpen();
	const [mode, choose] = useContactsLayout();
	const narrow = useNarrowViewport();
	const header = useRef<HTMLDivElement>(null);
	useLayoutEffect(() => {
		const browse = header.current?.closest<HTMLElement>("[data-coding-browse]");
		if (!narrow && browse) return watchNames(browse);
	}, [narrow]);
	return (
		<div className={styles.header} data-rb-contacts={narrow ? undefined : mode} ref={header}>
			<button
				type="button"
				aria-expanded={open}
				className={styles.tree}
				data-rb-tree={open ? "open" : "folded"}
				onClick={() => setOpen(!open)}
			>
				<ChevronRightIcon aria-hidden="true" />
				全部项目与会话
			</button>
			{narrow ? null : (
				<select
					aria-label="联系人列表样式"
					className={styles.layout}
					value={mode}
					onChange={(event) => {
						const next = variants.find((item) => item === event.currentTarget.value);
						if (next) choose(next);
					}}
				>
					{variants.map((variant) => (
						<option key={variant} value={variant}>
							{variant} {labels[variant]}
						</option>
					))}
				</select>
			)}
		</div>
	);
}
