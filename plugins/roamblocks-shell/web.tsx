// Pi Roam's window shell, reworked: the page's top row is the window's, and one side bar holds what the chrome's bar
// and the coding app's rail kept in bars of their own.
//
// In place of the chrome's title bar (`TitleBarView`) this draws a strip across the window's top and the side bar at
// the window's start, below it. The strip holds the Pi mark and the rail's collapse control at its start, the page's
// tab bands inside it, and the right side bar's control before the window's buttons. The side bar holds the statuses
// at its head, the rail's Inbox and Settings and the account at its foot. Search and New are the rail's alone (the
// native controls, `shell.css`): one place for each, not a second pair here.
//
// In place of the rail's foot (`RailFootView`) it puts the rail's Inbox and Settings into the side bar and the rail's
// collapse control into the strip. The rail's own collapsed column is not drawn at all. The right side bar's control
// is drawn from inside the session (`ComposerFooterView`), where its side views are known.
//
// A phone keeps its own bar and the rail's drawer.

import { IconButton, Sidebar } from "@earendil-works/elanor-react";
import { defineFacet, type ThingId } from "@earendil-works/pi-roam/v1";
import {
	CloseIcon,
	Components,
	componentOf,
	createPortal,
	DockToRightIcon,
	homePath,
	InboxIcon,
	PiMark,
	pageHold,
	SettingsIcon,
	useLinkHref,
	useMe,
} from "@earendil-works/pi-roam/v1/web";
import { PersonInitial, TitleBarView, type TitleBarViewProps } from "@earendil-works/pi-roam/v1/web/chrome";
import {
	CodingRailSections,
	type RailFootModel,
	RailFootView,
	type SessionTab,
	type SessionTabPick,
	type SessionTabs,
	useSessionTabs,
} from "@earendil-works/pi-roam/v1/web/coding";
import { ComposerFooterView, type ComposerFooterViewProps } from "@earendil-works/pi-roam/v1/web/transcript";
import { type ReactNode, type RefObject, useLayoutEffect, useRef, useState, useSyncExternalStore } from "react";
import { AssistantEntry, AssistantWelcome, BotsList } from "./assistant.tsx";
import { BotsList as BotsListView } from "./bots.tsx";
import { Entry } from "./entry.tsx";
import { Guard } from "./guard.tsx";
import { shellPlugin } from "./plugin.ts";
import { TreeToggle } from "./rail.tsx";
import { canReopen, repairCurrentArea, repairSavedAreas } from "./recovery.ts";
import { Welcome } from "./welcome.tsx";
import "./shell.css";

export default defineFacet((_host, self) => {
	repairCurrentArea();
	self.contribute(Components, [
		componentOf(AssistantEntry, Entry),
		componentOf(AssistantWelcome, Welcome),
		componentOf(BotsList, BotsListView),
		componentOf(TitleBarView, SideBar, { replaces: true }),
		componentOf(RailFootView, ShellFoot, { replaces: true }),
		componentOf(ComposerFooterView, ShellFooter, { replaces: true }),
	]);
	// One fold for both native sections, after BOTs (5) and before Pinned (10) and Places (50).
	self.contribute(CodingRailSections, [
		{ slot: "body", order: 8, part: shellPlugin.id("tree"), component: TreeToggle },
	]);
	pageHold(self, Shell);
});

// The places the rail's foot and the session's footer are drawn into: the strip's start, the strip's end and the
// side bar's foot. They are drawn by the rail and the session, the places by the side bar: each hears of the
// other's elements here.

type Places = {
	readonly start: HTMLElement | null;
	readonly end: HTMLElement | null;
	readonly foot: HTMLElement | null;
};

let places: Places = { start: null, end: null, foot: null };
const placeListeners = new Set<() => void>();

function setPlace(which: keyof Places, element: HTMLElement | null) {
	if (places[which] === element) return;
	places = { ...places, [which]: element };
	for (const listener of placeListeners) listener();
}

function usePlaces(): Places {
	return useSyncExternalStore(
		(listener) => {
			placeListeners.add(listener);
			return () => {
				placeListeners.delete(listener);
			};
		},
		() => places,
	);
}

/**
 * In place of the window's title bar: the strip at the window's top and the side bar at the window's start. The
 * page's own bar items and title have no place here and are left out. A phone keeps its bar.
 */
export function SideBar(model: TitleBarViewProps) {
	const { BuiltIn } = model;
	const nav = useRef<HTMLElement>(null);
	useStatusTitles(nav);
	if (model.form === "phone") return <BuiltIn {...model} />;
	return (
		<Guard fallback={<BuiltIn {...model} />}>
			<div className="shell-strip">
				<Home />
				<span className="shell-strip-slot" ref={(element) => setPlace("start", element)} />
			</div>
			<div className="shell-strip shell-strip-end">
				<span className="shell-strip-slot" ref={(element) => setPlace("end", element)} />
			</div>
			<nav aria-label="Pi" className="shell-side" ref={nav}>
				<div className="shell-side-group">
					{model.plugins}
					{model.connection}
				</div>
				<div className="shell-side-group">
					<span className="shell-strip-slot" ref={(element) => setPlace("foot", element)} />
					<Account account={model.account} />
				</div>
			</nav>
		</Guard>
	);
}

/**
 * In place of the rail's foot: its collapse control in the strip's start, its Inbox and Settings in the side bar's
 * foot. The things switch has no place here. The phone's drawer keeps a control that closes it.
 */
export function ShellFoot({ model }: { readonly model: RailFootModel }) {
	const { start, foot } = usePlaces();
	const { frame, inbox, settings } = model;
	if (frame.kind === "drawer") {
		return (
			<IconButton aria-label="关闭" density="compact" hierarchy="tertiary" onClick={frame.close}>
				<CloseIcon />
			</IconButton>
		);
	}
	if (start === null || foot === null) return null;
	return (
		<Guard fallback={null}>
			{createPortal(
				<Sidebar.Trigger
					aria-expanded={!frame.collapsed}
					aria-label={frame.collapsed ? "展开侧栏" : "收起侧栏"}
					// biome-ignore lint/a11y/useValidAriaValues: omit Elanor's default toggle state; this disclosure announces aria-expanded instead.
					aria-pressed={undefined}
					className="shell-strip-toggle"
				>
					<DockToRightIcon aria-hidden="true" />
				</Sidebar.Trigger>,
				start,
			)}
			{createPortal(
				<>
					{inbox === undefined ? null : (
						<IconButton
							aria-label={inbox.label}
							aria-pressed={inbox.pressed}
							className="shell-side-button"
							density="compact"
							hierarchy="tertiary"
							onClick={inbox.toggle}
							title={inbox.tip}
						>
							<InboxIcon />
						</IconButton>
					)}
					{settings === undefined ? null : (
						<IconButton
							aria-label="设置"
							aria-pressed={settings.pressed}
							className="shell-side-button"
							density="compact"
							hierarchy="tertiary"
							onClick={settings.toggle}
							title="设置"
						>
							<SettingsIcon />
						</IconButton>
					)}
				</>,
				foot,
			)}
		</Guard>
	);
}

/**
 * The session's composer footer as the page draws it, and the right side bar's control in the strip's end, drawn
 * from here because the session's tabs are known only inside its area. Only the footer on screen draws the control.
 */
export function ShellFooter(props: ComposerFooterViewProps) {
	const { BuiltIn } = props;
	const tabs = useSessionTabs();
	const { end } = usePlaces();
	const here = useRef<HTMLSpanElement>(null);
	const [onScreen, setOnScreen] = useState(false);
	useLayoutEffect(() => {
		const element = here.current;
		if (element === null) return;
		const seen = new IntersectionObserver((entries) => setOnScreen(entries.some((entry) => entry.isIntersecting)));
		seen.observe(element);
		return () => seen.disconnect();
	}, []);
	return (
		<>
			<BuiltIn {...props} />
			<span className="shell-here" ref={here} />
			{end === null || tabs === undefined || !onScreen ? null : createPortal(<RightToggle tabs={tabs} />, end)}
		</>
	);
}

/**
 * The pick that opens `view` again, read from its pane's name: a side view's pane is `side:<part>` or
 * `side:<part>/<piece>…`, a thing's `thing:<id>`.
 */
function pickOf(view: SessionTab): SessionTabPick | undefined {
	if (view.kind === "thing" && view.pane.startsWith("thing:")) {
		return { kind: "thing", thing: view.pane.slice("thing:".length) as ThingId };
	}
	if (view.kind === "part" && view.pane.startsWith("side:")) {
		const part = view.pane.slice("side:".length).split("/")[0];
		return part === undefined || part === "" ? undefined : { kind: "part", part };
	}
	return undefined;
}

/** The side view closed last, to open again. */
let lastPick: SessionTabPick | undefined;

/** The right side bar's control: closes the session's side views, or opens the one closed last. */
function RightToggle({ tabs }: { readonly tabs: SessionTabs }) {
	const views = tabs.views.filter((view) => view.kind !== "transcript");
	const open = views.length > 0;
	const press = () => {
		if (open) {
			lastPick = pickOf(views[0]!);
			tabs.close(views.map((view) => view.pane));
			return;
		}
		const first = tabs.entries.find((entry) => canReopen(entry.part, tabs.entries));
		if (lastPick?.kind === "part" && !canReopen(lastPick.part, tabs.entries)) lastPick = undefined;
		const pick = lastPick ?? (first === undefined ? undefined : { kind: "part" as const, part: first.part });
		if (pick !== undefined) tabs.open(pick);
	};
	return (
		<button
			aria-expanded={open}
			aria-label={open ? "收起右侧栏" : "展开右侧栏"}
			className="shell-strip-toggle shell-strip-toggle-end"
			onClick={press}
			type="button"
		>
			<DockToRightIcon aria-hidden="true" />
		</button>
	);
}

/**
 * The side bar's statuses say their words in a tooltip too: the narrow column draws their icons alone. Each status
 * names itself (`aria-label`) as the page changes it; the title follows on its link, or on the status where it has none.
 */
function useStatusTitles(nav: RefObject<HTMLElement | null>) {
	useLayoutEffect(() => {
		const element = nav.current;
		if (element === null) return;
		const title = () => {
			try {
				for (const status of element.querySelectorAll<HTMLElement>("[data-plugins-chip], [data-connection]")) {
					const words = status.getAttribute("aria-label");
					const holder = status.closest<HTMLElement>("[data-plugins-link]") ?? status;
					if (words !== null && holder.title !== words) holder.title = words;
				}
			} catch {
				// A tooltip is a nicety: a failure here must never take the page down.
			}
		};
		const changes = new MutationObserver(title);
		changes.observe(element, { childList: true, subtree: true, attributes: true, attributeFilter: ["aria-label"] });
		title();
		return () => changes.disconnect();
	}, [nav]);
}

/** The Pi mark, a link to Home. */
function Home() {
	const href = useLinkHref();
	return (
		<a aria-label="主页" className="shell-side-link" href={href(homePath([]))}>
			<PiMark size={20} />
		</a>
	);
}

/**
 * The person at the foot of the bar: their initial in a round container. The chrome's own account link fills the
 * container unseen (its name takes no colour), so a press opens their settings as it does in the bar.
 */
function Account({ account }: { readonly account: ReactNode }) {
	const me = useMe();
	const name = me?.kind === "person" ? me.name : undefined;
	if (name === undefined) return null;
	return (
		<span className="shell-side-account">
			{account}
			<PersonInitial name={name} />
		</span>
	);
}

/** The page's life: the top bands kept clear of the strip and the window's buttons. */
export function Shell() {
	const me = useMe();
	const person = me?.kind === "person" ? me.person : undefined;
	useLayoutEffect(() => {
		if (person) repairSavedAreas(person);
	}, [person]);
	useTopBands();
	return null;
}

// The top bands of a pane layout (`data-pane-tabs`): which of them sit in the window's top row, and how much of each
// the strip and the window's buttons take.

/** The room between a band's controls and the strip. */
const ROOM = 12;

/** The row's height in pixels: the host's titlebar area, at least a touch target. */
function rowHeight(): number {
	const height = Number.parseFloat(document.documentElement.style.getPropertyValue("--titlebar-area-height"));
	return Number.isFinite(height) ? Math.max(44, height) : 44;
}

/** Where the host's titlebar area ends, in pixels from the window's start; the window's end without a host. */
function areaEnd(): number {
	const root = document.documentElement;
	const x = Number.parseFloat(root.style.getPropertyValue("--titlebar-area-x"));
	const width = Number.parseFloat(root.style.getPropertyValue("--titlebar-area-width"));
	return Number.isFinite(x) && Number.isFinite(width) ? x + width : window.innerWidth;
}

/**
 * Marks the pane bands that sit in the window's top row (`data-shell-top`) and gives each the room the strip takes
 * from it at its start (`--shell-clear-left`) and the strip's end and the window's buttons take at its end
 * (`--shell-clear-right`). The dividers between those bands are marked too (`data-shell-row`): they start below
 * the row. Runs before each paint that adds or removes a band, so the row never shows a band unmarked.
 *
 * A band is in the row when it starts where the highest band on the page starts, and the highest is near the window's
 * top. The place is read against the other bands, not against the window: the row's own room (the strips that keep
 * it clear where no band is marked) moves every band down together until one is marked.
 */
function useTopBands() {
	useLayoutEffect(() => {
		const bands = () => document.querySelectorAll<HTMLElement>("[data-pane-tabs]");
		const place = () => {
			try {
				const row = rowHeight();
				const start = document.querySelector<HTMLElement>(".shell-strip:not(.shell-strip-end)");
				const end = document.querySelector<HTMLElement>(".shell-strip-end");
				const clearOfStart = (start === null ? 0 : start.getBoundingClientRect().right) + ROOM;
				const clearOfEnd = end === null ? areaEnd() : Math.min(areaEnd(), end.getBoundingClientRect().left - ROOM);
				const all = [...bands()].map((band) => ({ band, at: band.getBoundingClientRect() }));
				const highest = Math.min(...all.map(({ at }) => at.top));
				const inRow = Number.isFinite(highest) && highest < row * 2.5;
				for (const { band, at } of all) {
					const top = inRow && at.top - highest < 2;
					if (top !== band.hasAttribute("data-shell-top")) band.toggleAttribute("data-shell-top", top);
					band.style.setProperty(
						"--shell-clear-left",
						`${top ? Math.max(0, Math.round(clearOfStart - at.left)) : 0}px`,
					);
					band.style.setProperty(
						"--shell-clear-right",
						`${top ? Math.max(0, Math.round(at.right - clearOfEnd)) : 0}px`,
					);
				}
				// A divider between two bands of the row starts below it.
				for (const divider of document.querySelectorAll<HTMLElement>("[data-pane-divider][data-direction='row']")) {
					divider.toggleAttribute("data-shell-row", inRow && divider.getBoundingClientRect().top - highest < 2);
				}
			} catch {
				// The row keeps whatever it had: a failure here must never take the page down.
			}
		};
		const changes = new MutationObserver(place);
		changes.observe(document.body, { childList: true, subtree: true });
		const sizes = new ResizeObserver(place);
		sizes.observe(document.documentElement);
		place();
		return () => {
			changes.disconnect();
			sizes.disconnect();
			for (const band of bands()) {
				band.removeAttribute("data-shell-top");
				band.style.removeProperty("--shell-clear-left");
				band.style.removeProperty("--shell-clear-right");
			}
			for (const divider of document.querySelectorAll<HTMLElement>("[data-pane-divider][data-shell-row]")) {
				divider.removeAttribute("data-shell-row");
			}
		};
	}, []);
}
