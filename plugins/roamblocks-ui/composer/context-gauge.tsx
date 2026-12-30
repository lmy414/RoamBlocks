import { createPortal } from "@earendil-works/pi-roam/v1/web";
import styles from "./composer.module.css";

export type Reading = {
	button: HTMLButtonElement;
	value: number;
	semantic: "neutral" | "warning" | "negative";
};

// Pi 的未知占用与已知零值同为 0。只读原生量表的数值属性，保留两种零值的原始显示。
export function readGauge(panel: HTMLElement): Reading | null {
	const buttons = panel.querySelectorAll<HTMLButtonElement>(
		':scope > [data-composer-footer] [data-composer-figures] > button[data-figure="context"]',
	);
	if (buttons.length !== 1) return null;
	const button = buttons[0];
	if (!button.getAttribute("aria-label") || button.querySelector("[data-figure-loading]")) return null;
	if (button.querySelectorAll(":scope > [data-figure-value]").length !== 1) return null;
	const meters = button.querySelectorAll<HTMLElement>(':scope > [role="meter"]');
	if (meters.length !== 1) return null;
	const meter = meters[0];
	if (meter.getAttribute("aria-valuemin") !== "0" || meter.getAttribute("aria-valuemax") !== "100") return null;
	const raw = meter.getAttribute("aria-valuenow");
	if (!raw || !/^\d+(?:\.\d+)?(?:e[+-]?\d+)?$/i.test(raw)) return null;
	const value = Number(raw);
	if (!(value > 0 && value <= 100)) return null;
	const semantic = meter.getAttribute("data-semantic");
	if (semantic !== "neutral" && semantic !== "warning" && semantic !== "negative") return null;
	return { button, value, semantic };
}

export function ContextGauge({ button, value, semantic }: Reading) {
	const rounded = Math.round(value);
	return createPortal(
		<span aria-hidden="true" className={styles.gauge} data-rb-context-gauge={semantic}>
			<svg
				aria-hidden="true"
				viewBox="0 0 14 14"
				fill="none"
				stroke="currentColor"
				strokeWidth="2"
				focusable="false"
			>
				<circle cx="7" cy="7" r="5" className={styles.ringTrack} />
				<circle
					cx="7"
					cy="7"
					r="5"
					pathLength="100"
					strokeDasharray="100"
					strokeDashoffset={100 - value}
					transform="rotate(-90 7 7)"
				/>
			</svg>
			{rounded >= 70 && <span className={styles.percent}>{rounded}%</span>}
		</span>,
		button,
	);
}
