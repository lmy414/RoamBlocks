// Pi Roam's window shell, reworked: no title bar of its own, and a side bar of the window's own for the account.
//
// The page's top row is the window's: the main area starts at the window's top, and a pane layout's top bands of tabs
// fill the row, clear of the window's buttons. What the chrome put in its bar (the account, the Plugins status, the
// connection) goes into a narrow side bar drawn here in place of the bar (`SideBar`, the `TitleBarView` token).
//
// Where the side bar sits and where the account is in it is a variation with three candidates, switched live by the
// pill at the window's bottom end; the chosen one is `data-shell-side` on the root and `shell.css` draws it:
//
//   a  最左 · 账号在底  the bar at the window's start, the account at its foot
//   b  最左 · 账号在顶  the bar at the window's start, the account at its head
//   c  最右 · 账号在底  the bar at the window's end, under the window's buttons, the account at its foot
//
// A phone keeps its own bar.

import { defineFacet } from "@earendil-works/pi-roam/v1";
import {
	Components,
	componentOf,
	homePath,
	PiMark,
	pageHold,
	useLinkHref,
	useMe,
} from "@earendil-works/pi-roam/v1/web";
import { PersonInitial, TitleBarView, type TitleBarViewProps } from "@earendil-works/pi-roam/v1/web/chrome";
import { Component, type ReactNode, useLayoutEffect, useSyncExternalStore } from "react";
import "./shell.css";

export default defineFacet((_host, self) => {
	self.contribute(Components, [componentOf(TitleBarView, SideBar, { replaces: true })]);
	pageHold(self, Shell);
});

// The candidates of the side bar, in the order the pill shows them.

const CANDIDATES = [
	{ id: "a", title: "最左 · 账号在底" },
	{ id: "b", title: "最左 · 账号在顶" },
	{ id: "c", title: "最右 · 账号在底" },
] as const;

type Choice = (typeof CANDIDATES)[number]["id"];

const STORAGE = "dev.roamblocks.shell.side-bar";

function read(): Choice {
	try {
		const value = localStorage.getItem(STORAGE);
		return CANDIDATES.some((candidate) => candidate.id === value) ? (value as Choice) : "a";
	} catch {
		return "a";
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

/**
 * The side bar in place of the window's title bar: Home at one end, the account at the other, the statuses with
 * Home. The page's own bar items and title have no place here and are left out. A phone keeps its bar.
 */
export function SideBar(model: TitleBarViewProps) {
	const { BuiltIn } = model;
	if (model.form === "phone") return <BuiltIn {...model} />;
	return (
		<Guard fallback={<BuiltIn {...model} />}>
			<nav aria-label="Pi" className="shell-side">
				<div className="shell-side-group">
					<Home />
					{model.plugins}
					{model.connection}
				</div>
				<div className="shell-side-group">
					<Account account={model.account} />
				</div>
			</nav>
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

/** The person: their initial in a circle, a link to their own settings (the chrome's account link, read for its address). */
function Account({ account }: { readonly account: ReactNode }) {
	const me = useMe();
	const name = me?.kind === "person" ? me.name : undefined;
	const href = hrefOf(account);
	if (name === undefined || href === undefined) return <>{account}</>;
	return (
		<a aria-label={`${name} 的设置`} className="shell-side-link" href={href} title={name}>
			<PersonInitial name={name} />
		</a>
	);
}

/** The address of the link `node` is, if it is a link. */
function hrefOf(node: ReactNode): string | undefined {
	if (typeof node !== "object" || node === null || !("props" in node)) return undefined;
	const { href } = (node as { props: { href?: unknown } }).props;
	return typeof href === "string" ? href : undefined;
}

/** The page's life: the chosen candidate on the root, the top bands kept clear of the window's buttons, the pill. */
export function Shell() {
	const picked = useChoice();
	useLayoutEffect(() => {
		document.documentElement.dataset.shellSide = picked;
	}, [picked]);
	useTopBands();
	return (
		<Guard fallback={null}>
			<Switcher picked={picked} />
		</Guard>
	);
}

/** The pill: the variation's name, its candidates, the chosen one's title. */
function Switcher({ picked }: { readonly picked: Choice }) {
	return (
		// biome-ignore lint/a11y/useSemanticElements: a fieldset lays its legend outside its flex row; these are buttons, not fields.
		<div aria-label="侧栏布局候选" className="shell-switcher" role="group">
			<span className="shell-switcher-label">侧栏</span>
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

// The top bands of a pane layout (`data-pane-tabs`): which of them sit in the window's top row, and how much of each
// the window's buttons take.

/** The room between a band's last control and the window's buttons. */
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
 * Marks the pane bands that sit in the window's top row (`data-shell-top`) and gives each the room the window's
 * buttons take from it (`--shell-clear-right`). Runs before each paint that adds or removes a band, so the row never
 * shows a band unmarked.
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
				const corner = areaEnd();
				const all = [...bands()].map((band) => ({ band, at: band.getBoundingClientRect() }));
				const highest = Math.min(...all.map(({ at }) => at.top));
				const inRow = Number.isFinite(highest) && highest < row * 2.5;
				for (const { band, at } of all) {
					const top = inRow && at.top - highest < 2;
					if (top !== band.hasAttribute("data-shell-top")) band.toggleAttribute("data-shell-top", top);
					band.style.setProperty(
						"--shell-clear-right",
						`${top ? Math.max(0, Math.round(at.right - corner + ROOM)) : 0}px`,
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
				band.style.removeProperty("--shell-clear-right");
			}
		};
	}, []);
}
