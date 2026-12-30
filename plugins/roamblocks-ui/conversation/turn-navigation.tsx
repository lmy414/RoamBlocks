import { ArrowUpwardIcon, createPortal, useMessages } from "@earendil-works/pi-roam/v1/web";
import { Component, type KeyboardEvent, type ReactNode, useLayoutEffect, useRef, useState } from "react";
import { ToneButton, ToneScope } from "../shared/index.ts";
import { messages } from "./actions.tsx";
import { keepFocus } from "./download.ts";
import styles from "./turn-navigation.module.css";
import { buildTurns, currentTurn, scrollPosition, trackSize } from "./turns.ts";

const sectionSelector = "[data-transcript]";
const scrollerSelector = "[data-transcript-scroller]";
const hidden = "[data-pane-kept], [hidden], [inert], [aria-hidden=true], [data-restoring], [data-scroll-wanted]";
const desktop = "(min-width: 48rem) and (pointer: fine)";

type Pane = {
	section: HTMLElement;
	conversation: string;
	session: string | undefined;
	scroller: HTMLElement;
	content: HTMLElement;
	list: HTMLElement;
};

type Marker = {
	row: HTMLElement;
	key: string;
	top: number;
	width: number;
};

function paneFor(section: HTMLElement): Pane | null {
	const conversation = section.dataset.transcript;
	if (!conversation?.trim() || !section.isConnected || section.closest(hidden)) return null;
	const owner = section.closest<HTMLElement>("[data-coding-session], [data-transcript-session]");
	const session = owner?.dataset.codingSession ?? owner?.dataset.transcriptSession;
	const subagent = section.closest<HTMLElement>("[data-subagents-pane]");
	if ((owner && !session) || (subagent && subagent.dataset.subagentsPane !== conversation)) return null;
	const scrollers = Array.from(section.querySelectorAll<HTMLElement>(scrollerSelector)).filter(
		(node) => node.closest(sectionSelector) === section,
	);
	if (scrollers.length !== 1) return null;
	const scroller = scrollers[0];
	const list = scroller.parentElement;
	const contents = scroller.querySelectorAll<HTMLElement>(":scope > [data-selectable]");
	if (!list || contents.length !== 1 || scroller.closest(hidden)) return null;
	const content = contents[0];
	if (content.closest(hidden) || list.closest(sectionSelector) !== section) return null;
	return { section, conversation, session, scroller, content, list };
}

function samePane(pane: Pane, next: Pane | null) {
	return (
		next !== null &&
		pane.conversation === next.conversation &&
		pane.session === next.session &&
		pane.scroller === next.scroller &&
		pane.content === next.content &&
		pane.list === next.list
	);
}

function eligible(pane: Pane, media: MediaQueryList) {
	const { scroller, content, list } = pane;
	if (
		!media.matches ||
		scroller.clientWidth < 640 ||
		scroller.clientHeight < 176 ||
		scroller.scrollHeight <= scroller.clientHeight + 4 ||
		scroller.scrollWidth > scroller.clientWidth + 1
	)
		return false;
	const layout = getComputedStyle(scroller);
	if (layout.visibility === "hidden" || layout.direction === "rtl" || getComputedStyle(list).position !== "relative")
		return false;
	const visible = scroller.getBoundingClientRect();
	const bounds = list.getBoundingClientRect();
	const column = content.getBoundingClientRect();
	const right = visible.left + scroller.clientLeft + scroller.clientWidth;
	const gap = right - column.right + parseFloat(getComputedStyle(content).paddingRight);
	if (
		!visible.width ||
		!visible.height ||
		!column.width ||
		!bounds.width ||
		!bounds.height ||
		!Number.isFinite(gap) ||
		gap < 28
	)
		return false;
	const dock = pane.section.closest("[data-coding-area]")?.querySelector<HTMLElement>(":scope > [data-rb-dock]");
	const rail = dock?.getBoundingClientRect();
	if (rail && rail.left < right && rail.right > right - 28) return false;
	return true;
}

function readMarkers({ content, scroller, section }: Pane) {
	const rows: HTMLElement[] = [];
	const keys = new Set<string>();
	const positions = [];
	const viewport = scroller.getBoundingClientRect();
	const start =
		scroller.scrollTop + (scroller.hasAttribute("data-reversed") ? scroller.scrollHeight - scroller.clientHeight : 0);
	for (const row of content.children) {
		if (
			!(row instanceof HTMLElement) ||
			!row.hasAttribute("data-row-key") ||
			row.closest(sectionSelector) !== section
		)
			continue;
		const articles = row.querySelectorAll<HTMLElement>(
			":scope > article:is([data-transcript-user], [data-transcript-answer])",
		);
		if (!articles.length) continue;
		const article = articles[0];
		const key = row.dataset.rowKey;
		if (
			!key ||
			keys.has(key) ||
			articles.length !== 1 ||
			article.closest(hidden) ||
			article.closest(sectionSelector) !== section ||
			getComputedStyle(row).visibility === "hidden" ||
			getComputedStyle(article).visibility === "hidden"
		)
			return [];
		const rect = row.getBoundingClientRect();
		const top = rect.top - viewport.top + start;
		if (!rect.height || !Number.isFinite(top) || top < (positions.at(-1)?.top ?? 0) - 1) return [];
		keys.add(key);
		rows.push(row);
		positions.push({ own: article.dataset.transcriptUser === "own", top, bottom: top + rect.height });
	}
	return buildTurns(positions).map(({ row, top, width }) => ({
		row: rows[row],
		key: rows[row].dataset.rowKey!,
		top,
		width,
	}));
}

function measure(pane: Pane, media: MediaQueryList) {
	if (!samePane(pane, paneFor(pane.section)) || !eligible(pane, media)) return null;
	const { scroller, list, content } = pane;
	const markers = readMarkers(pane);
	const bounds = list.getBoundingClientRect();
	const visible = scroller.getBoundingClientRect();
	const bottom = parseFloat(getComputedStyle(content).paddingBottom) || 0;
	const room = scroller.clientHeight - bottom - 64;
	const track = trackSize(markers.length, room);
	if (!track) return null;
	const right = bounds.right - (visible.left + scroller.clientLeft + scroller.clientWidth) + 2;
	const top = visible.top - bounds.top + (room - track.height) / 2 + 16;
	return { markers, track, right, top };
}

type Layout = NonNullable<ReturnType<typeof measure>>;

function active(scroller: HTMLElement, markers: Marker[]) {
	const maximum = scroller.scrollHeight - scroller.clientHeight;
	const top = scroller.scrollTop + (scroller.hasAttribute("data-reversed") ? maximum : 0);
	return currentTurn(markers, top, scroller.clientHeight, maximum);
}

function jump(pane: Pane, marker: Marker, media: MediaQueryList) {
	const { scroller, content, section } = pane;
	if (
		!samePane(pane, paneFor(section)) ||
		!eligible(pane, media) ||
		marker.row.parentElement !== content ||
		marker.row.dataset.rowKey !== marker.key ||
		marker.row.closest(hidden) ||
		!marker.row.querySelector(":scope > article[data-transcript-user=own]:not([hidden], [inert], [aria-hidden=true])")
	)
		return;
	const maximum = scroller.scrollHeight - scroller.clientHeight;
	const reversed = scroller.hasAttribute("data-reversed");
	const top = scroller.scrollTop + (reversed ? maximum : 0);
	const row = marker.row.getBoundingClientRect();
	if (!row.height) return;
	const target = row.top - scroller.getBoundingClientRect().top + top - 32;
	if (Number.isFinite(target)) scroller.scrollTop = scrollPosition(target, maximum, reversed);
}

function Track({ layout, current, visit }: { layout: Layout; current: number; visit: (marker: Marker) => void }) {
	const { t } = useMessages(messages);
	const { markers, track, right, top } = layout;
	const rail = useRef<HTMLDivElement>(null);
	const [focused, setFocused] = useState<number>();
	const selected = Math.min(focused ?? current, markers.length - 1);
	useLayoutEffect(() => {
		const host = rail.current;
		if (!host || host.matches(":hover")) return;
		const y = selected * track.step;
		if (y < host.scrollTop) host.scrollTop = y;
		else if (y + 8 > host.scrollTop + track.height) host.scrollTop = y + 8 - track.height;
	}, [selected, track.step, track.height]);

	function move(event: KeyboardEvent<HTMLButtonElement>, index: number) {
		if (event.ctrlKey || event.altKey || event.metaKey || event.shiftKey) return;
		const last = markers.length - 1;
		const byKey: Record<string, number> = {
			ArrowUp: Math.max(0, index - 1),
			ArrowDown: Math.min(last, index + 1),
			Home: 0,
			End: last,
		};
		const next = byKey[event.key];
		if (!Number.isInteger(next)) return;
		event.preventDefault();
		event.stopPropagation();
		rail.current?.querySelectorAll<HTMLButtonElement>("[data-rb-turn]")[next]?.focus({ preventScroll: true });
	}
	return (
		<>
			<ToneScope
				ref={rail}
				className={styles.track}
				data-rb-turn-track=""
				role="group"
				aria-label={t("turns")}
				style={{ right, top, height: track.height }}
				onBlur={(event) => {
					if (!event.currentTarget.contains(event.relatedTarget)) setFocused(undefined);
				}}
			>
				{markers.map((marker, index) => (
					<ToneButton
						key={marker.key}
						size="sm"
						variant="ghost"
						className={styles.mark}
						data-rb-turn={index + 1}
						data-rb-turn-current={index === current ? "" : undefined}
						aria-current={index === current ? "step" : undefined}
						aria-label={t("turn", index + 1)}
						title={t("turn", index + 1)}
						tabIndex={index === selected ? 0 : -1}
						style={{ height: index === markers.length - 1 ? 8 : track.step }}
						onFocus={() => setFocused(index)}
						onKeyDown={(event) => move(event, index)}
						onPointerDown={keepFocus}
						onMouseDown={keepFocus}
						onClick={() => visit(marker)}
					>
						<span style={{ width: marker.width }} />
					</ToneButton>
				))}
			</ToneScope>
			{current > 0 && (
				<ToneButton
					className={styles.previous}
					data-rb-previous-turn=""
					variant="secondary"
					size="sm"
					aria-label={t("previous")}
					title={t("previous")}
					onPointerDown={keepFocus}
					onMouseDown={keepFocus}
					onClick={() => visit(markers[current - 1])}
				>
					<ArrowUpwardIcon aria-hidden />
				</ToneButton>
			)}
		</>
	);
}

function Timeline({ pane }: { pane: Pane }) {
	const [layout, setLayout] = useState<Layout | null>(null);
	const [current, setCurrent] = useState(0);
	const media = useRef<MediaQueryList | null>(null);
	useLayoutEffect(() => {
		const { section, scroller, content } = pane;
		const desktopMedia = window.matchMedia(desktop);
		media.current = desktopMedia;
		let frame = 0;
		let dirty = false;
		let measured: Layout | null = null;
		function refresh() {
			frame = 0;
			try {
				if (dirty) {
					measured = measure(pane, desktopMedia);
					dirty = false;
					setLayout(measured);
				}
				if (measured) setCurrent(active(scroller, measured.markers));
			} catch {
				measured = null;
				setLayout(null);
			}
		}
		function scroll() {
			if (!frame) frame = requestAnimationFrame(refresh);
		}
		function update() {
			dirty = true;
			scroll();
		}
		const sizes = new ResizeObserver(update);
		sizes.observe(scroller);
		sizes.observe(content, { box: "border-box" });
		const changes = new MutationObserver((records) => {
			if (
				records.some((record) => {
					const target = record.target;
					if (!(target instanceof Element)) return false;
					if (target === content || target === scroller || target === section) return true;
					return target.parentElement === content || target.parentElement?.parentElement === content;
				})
			)
				update();
		});
		changes.observe(section, {
			childList: true,
			subtree: true,
			attributes: true,
			attributeFilter: [
				"data-row-key",
				"data-transcript-user",
				"data-transcript-answer",
				"data-reversed",
				"data-pane-kept",
				"hidden",
				"inert",
				"aria-hidden",
				"data-restoring",
				"data-scroll-wanted",
			],
		});
		scroller.addEventListener("scroll", scroll, { passive: true });
		desktopMedia.addEventListener("change", update);
		window.addEventListener("resize", update);
		update();
		return () => {
			cancelAnimationFrame(frame);
			sizes.disconnect();
			changes.disconnect();
			scroller.removeEventListener("scroll", scroll);
			desktopMedia.removeEventListener("change", update);
			window.removeEventListener("resize", update);
			media.current = null;
		};
	}, [pane]);
	if (!layout) return null;
	return createPortal(
		<Track
			layout={layout}
			current={current}
			visit={(marker) => {
				if (!media.current) return;
				try {
					jump(pane, marker, media.current);
				} catch {
					setLayout(null);
				}
			}}
		/>,
		pane.list,
	);
}

class PaneBoundary extends Component<{ children: ReactNode }, { failed: boolean }> {
	state = { failed: false };
	static getDerivedStateFromError() {
		return { failed: true };
	}
	render() {
		return this.state.failed ? null : this.props.children;
	}
}

export function TurnNavigation() {
	const [panes, setPanes] = useState<{ pane: Pane; id: number }[]>([]);
	useLayoutEffect(() => {
		const mounted = new Map<HTMLElement, { pane: Pane; id: number }>();
		let id = 0;
		function sync(sections: Set<HTMLElement>) {
			let changed = false;
			for (const section of sections) {
				const previous = mounted.get(section);
				const pane = paneFor(section);
				if (previous && samePane(previous.pane, pane)) continue;
				if (pane) mounted.set(section, { pane, id: ++id });
				else if (previous) mounted.delete(section);
				else continue;
				changed = true;
			}
			if (changed) setPanes(Array.from(mounted.values()));
		}
		function collect(node: Element, sections: Set<HTMLElement>) {
			if (node instanceof HTMLElement && node.matches(sectionSelector)) sections.add(node);
			for (const section of node.querySelectorAll<HTMLElement>(sectionSelector)) sections.add(section);
		}
		sync(new Set(document.querySelectorAll<HTMLElement>(sectionSelector)));
		const observer = new MutationObserver((records) => {
			const sections = new Set<HTMLElement>();
			for (const record of records) {
				const target = record.target;
				if (!(target instanceof Element)) continue;
				const section = target.closest<HTMLElement>(sectionSelector);
				if (record.type === "attributes") {
					if (section) sections.add(section);
					if (target instanceof HTMLElement && mounted.has(target)) sections.add(target);
					if (!section) collect(target, sections);
					continue;
				}
				for (const node of [...record.addedNodes, ...record.removedNodes]) {
					if (!(node instanceof Element)) continue;
					if (
						section &&
						(node.matches(`${scrollerSelector}, [data-selectable]`) || node.querySelector(scrollerSelector))
					) {
						sections.add(section);
					}
					if (!section || node.matches(sectionSelector)) collect(node, sections);
				}
			}
			sync(sections);
		});
		observer.observe(document.documentElement, {
			childList: true,
			subtree: true,
			attributes: true,
			attributeFilter: [
				"data-transcript",
				"data-coding-session",
				"data-transcript-session",
				"data-subagents-pane",
				"data-transcript-scroller",
				"data-selectable",
				"data-pane-kept",
				"hidden",
				"inert",
				"aria-hidden",
				"data-restoring",
				"data-scroll-wanted",
			],
		});
		return () => observer.disconnect();
	}, []);
	return panes.map(({ pane, id }) => (
		<PaneBoundary key={id}>
			<Timeline pane={pane} />
		</PaneBoundary>
	));
}
