// Who may write the activation receipt (`ready.json`), and for which activation.
//
// `scripts/release.mjs` records the activation it is switching to in `rb-releases/state.json`, then switches the
// plugin folder and applies, then waits for that receipt. A receipt is only ever written for the activation a
// switch recorded for this very version; everything else stays silent and the switch reverts on its own.
//
// Two reporters may write it, and each one is evidence of something it really did:
// - The page: `web.tsx` mounts the release in the owner's browser and reports the activation the server gave it
//   (`Home.ready`). Builds that still ship a page use this.
// - The release's own server facet: the host starts it only after it built and loaded this copy, and only a copy
//   whose own coordinator program is on disk forks that child. A build without a page (native Pi Roam, Issue #43)
//   has no page to report, and inventing one would be worse than no receipt, so its server facet reports itself.
// Neither reporter can confirm a version it is not: both read `release.version` from their own build.
export type SwitchState = {
	current?: string;
	previous?: string;
	next?: string;
	upcoming?: string;
	target?: string;
	activation?: string;
	installing?: boolean;
	problem?: boolean;
};

/** The activation a page's report confirms, or undefined when it does not name this switch. */
export function pageReceipt(state: SwitchState, version: string, activation: string): string | undefined {
	return state.activation === activation && state.target === version ? activation : undefined;
}

/** The activation this build's own start confirms: only while a switch is installing it as the target. */
export function facetReceipt(state: SwitchState, version: string): string | undefined {
	return state.installing === true && state.target === version && state.activation ? state.activation : undefined;
}
