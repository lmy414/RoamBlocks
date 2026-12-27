// Pi Roam's window shell, reworked: the page's top row is the window's, and one side bar holds what the chrome's bar
// and the coding app's rail kept in bars of their own.
//
// In place of the chrome's title bar (`TitleBarView`) this draws the side bar at the window's start and a strip at
// the very top for the controls that open and close the rail. In place of the rail's foot (`RailFootView`) it puts
// the rail's Inbox and Settings into the side bar and the rail's collapse control into the strip. The rail's own
// collapsed column is not drawn at all: its New is a press on the rail's own New control, its Search the command
// menu's button.
//
// How far the strip reaches is a variation with three candidates, switched live by the pill at the window's bottom
// end; the chosen one is `data-shell-strip` on the root and `shell.css` draws it:
//
//   a  整条保护区      the strip is the window's own row, clear of the page: the collapse control and the Pi mark at
//                      its start, the window's buttons at its end; the page's tab bands sit in a row below it
//   b  标签在保护区里  the side bar runs the window's height; the strip is the row's start (the collapse control),
//                      the page's tab bands fill the row, clear of the strip and of the window's buttons
//   c  参考图          the strip runs the window's width with the page's tab bands inside it: the collapse control
//                      and the Pi mark at its start, a second collapse control before the window's buttons; the
//                      side bar starts below the strip
//
// A phone keeps its own bar and the rail's drawer.

import { IconButton, Sidebar } from "@earendil-works/elanor-react";
import { defineFacet } from "@earendil-works/pi-roam/v1";
import {
	AddIcon,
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
import { type RailFootModel, RailFootView } from "@earendil-works/pi-roam/v1/web/coding";
import { CommandMenuButton } from "@earendil-works/pi-roam/v1/web/commands";
import { Component, type ReactNode, useLayoutEffect, useState, useSyncExternalStore } from "react";
import "./shell.css";

export default defineFacet((_host, self) => {
	self.contribute(Components, [
		componentOf(TitleBarView, SideBar, { replaces: true }),
		componentOf(RailFootView, ShellFoot, { replaces: true }),
	]);
	pageHold(self, Shell);
});

// The candidates of the strip, in the order the pill shows them.

const CANDIDATES = [
	{ id: "a", title: "整条保护区" },
	{ id: "b", title: "标签在保护区里" },
	{ id: "c", title: "参考图" },
] as const;

type Choice = (typeof CANDIDATES)[number]["id"];

const STORAGE = "dev.roamblocks.shell.top-strip";

/** The candidate a device without a stored choice sees. */
const DEFAULT: Choice = "c";

function read(): Choice {
	try {
		const value = localStorage.getItem(STORAGE);
		return CANDIDATES.some((candidate) => candidate.id === value) ? (value as Choice) : DEFAULT;
	} catch {
		return DEFAULT;
	}
}

let choice: Choice = read();
const listeners = new Set<() => void>();

function setChoice(next: Choice) {
	choice = next;
	try {
		localStorage.setItem(STORAGE, next);
	} catch {
		// No storage: the choice lasts for this page only.
	}
	for (const listener of listeners) listener();
}

function subscribe(listener: () => void) {
	listeners.add(listener);
	return () => {
		listeners.delete(listener);
	};
}

function useChoice(): Choice {
	return useSyncExternalStore(subscribe, () => choice);
}

// The places the rail's foot is drawn into: the strip's start, the strip's end (candidate c) and the side bar's
// foot. The foot is drawn by the rail, the places by the side bar: each hears of the other's elements here.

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
 * In place of the window's title bar: the strip at the window's top with the rail's collapse control, and the side
 * bar at the window's start with Home, New, Search, the statuses and the account. The page's own bar items and title
 * have no place here and are left out. A phone keeps its bar.
 */
export function SideBar(model: TitleBarViewProps) {
	const { BuiltIn } = model;
	const picked = useChoice();
	if (model.form === "phone") return <BuiltIn {...model} />;
	const mark = <Home />;
	return (
		<Guard fallback={<BuiltIn {...model} />}>
			<div className="shell-strip">
				<span className="shell-strip-slot" ref={(element) => setPlace("start", element)} />
				{picked === "b" ? null : mark}
			</div>
			{picked === "c" ? (
				<div className="shell-strip shell-strip-end">
					<span className="shell-strip-slot" ref={(element) => setPlace("end", element)} />
				</div>
			) : null}
			<nav aria-label="Pi" className="shell-side">
				<div className="shell-side-group">
					{picked === "b" ? mark : null}
					<New />
					<CommandMenuButton tipSide="inline-end" />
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
 * In place of the rail's foot: its collapse control in the strip (both ends in candidate c), its Inbox and Settings
 * in the side bar's foot. The things switch has no place here. The phone's drawer keeps a control that closes it.
 */
export function ShellFoot({ model }: { readonly model: RailFootModel }) {
	const { start, end, foot } = usePlaces();
	const { frame, inbox, settings } = model;
	if (frame.kind === "drawer") {
		return (
			<IconButton aria-label="关闭" density="compact" hierarchy="tertiary" onClick={frame.close}>
				<CloseIcon />
			</IconButton>
		);
	}
	if (start === null || foot === null) return null;
	const trigger = (key: string) => (
		<Sidebar.Trigger
			aria-expanded={!frame.collapsed}
			aria-label={frame.collapsed ? "展开侧栏" : "收起侧栏"}
			// biome-ignore lint/a11y/useValidAriaValues: omit Elanor's default toggle state; this disclosure announces aria-expanded instead.
			aria-pressed={undefined}
			className="shell-strip-toggle"
			key={key}
		>
			<DockToRightIcon aria-hidden="true" />
		</Sidebar.Trigger>
	);
	return (
		<Guard fallback={null}>
			{createPortal(trigger("start"), start)}
			{end === null ? null : createPortal(trigger("end"), end)}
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
 * What the page shows instead of the shell's own drawing when that throws: the built-in bar, or nothing. A failure
 * here must never take the page down with it.
 */
class Guard extends Component<{ readonly fallback: ReactNode; readonly children: ReactNode }, { failed: boolean }> {
	state = { failed: false };

	static getDerivedStateFromError() {
		return { failed: true };
	}

	render() {
		return this.state.failed ? this.props.fallback : this.props.children;
	}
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

/** New: a press on the rail's own New control, wherever it is drawn. Nothing where the rail offers none. */
function New() {
	const [offered, setOffered] = useState(false);
	useLayoutEffect(() => {
		const look = () => setOffered(document.querySelector("[data-coding-new]") !== null);
		look();
		const changes = new MutationObserver(look);
		changes.observe(document.body, { childList: true, subtree: true });
		return () => changes.disconnect();
	}, []);
	if (!offered) return null;
	return (
		<IconButton
			aria-label="新建"
			className="shell-side-button"
			density="compact"
			hierarchy="tertiary"
			onClick={() => document.querySelector<HTMLElement>("[data-coding-new]")?.click()}
			title="新建"
		>
			<AddIcon />
		</IconButton>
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

/** The page's life: the top bands kept clear of the strip and the window's buttons, and the pill. */
export function Shell() {
	const picked = useChoice();
	useLayoutEffect(() => {
		document.documentElement.dataset.shellStrip = picked;
	}, [picked]);
	useTopBands(picked);
	return <Switcher picked={picked} />;
}

/** The pill: the variation's name, its candidates, the chosen one's title. */
function Switcher({ picked }: { readonly picked: Choice }) {
	return (
		// biome-ignore lint/a11y/useSemanticElements: a fieldset lays its legend outside its flex row; these are buttons, not fields.
		<div aria-label="顶栏布局候选" className="shell-switcher" role="group">
			<span className="shell-switcher-label">顶栏</span>
			{CANDIDATES.map((candidate) => (
				<button
					aria-pressed={candidate.id === picked}
					className="shell-switcher-choice"
					key={candidate.id}
					onClick={() => setChoice(candidate.id)}
					// A press switches the candidate without taking the focus from what the person is typing in.
					onMouseDown={(event) => event.preventDefault()}
					title={candidate.title}
					type="button"
				>
					{candidate.id.toUpperCase()}
				</button>
			))}
			<span className="shell-switcher-title">{CANDIDATES.find((candidate) => candidate.id === picked)?.title}</span>
		</div>
	);
}

// The top bands of a pane layout (`data-pane-tabs`): which of them sit in the window's top row (candidates b and c),
// and how much of each the strip and the window's buttons take.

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
 * (`--shell-clear-right`). Runs before each paint that adds or removes a band, so the row never shows a band
 * unmarked.
 *
 * A band is in the row when it starts where the highest band on the page starts, and the highest is near the window's
 * top. The place is read against the other bands, not against the window: the row's own room (the strips that keep
 * it clear where no band is marked) moves every band down together until one is marked.
 */
function useTopBands(picked: Choice) {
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
				const inRow = picked !== "a" && Number.isFinite(highest) && highest < row * 2.5;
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
		};
	}, [picked]);
}
