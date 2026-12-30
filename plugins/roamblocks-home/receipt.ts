// Who may write the activation receipt (`ready.json`), and for which activation.
//
// `scripts/release.mjs` records the activation it is switching to in `rb-releases/state.json`, then switches the
// plugin folder and applies, then waits for that receipt. A receipt is only ever written for the activation a
// switch recorded for this very version; everything else stays silent and the switch reverts on its own.
//
// Two reporters may write it, and each one is evidence of something it really did:
// - The page: `web.tsx` mounts the release in the owner's browser and reports the activation the server gave it
//   (`Home.ready`). Builds that still ship a page use this.
// - The release's own server facet, once this release's coordinator program answered it: the host starts the
//   facet only after it built and loaded this copy, the facet forks this copy's own coordinator program, and only
//   that child's answer, carrying the version it was built as, turns into a receipt. A fork that dies, hangs or
//   answers as another version writes nothing, and the switch reverts on its own.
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

/** The activation a switch is installing this very version as: what a reporter may confirm, before it reports. */
export function switching(state: SwitchState, version: string): string | undefined {
	return state.installing === true && state.target === version && state.activation ? state.activation : undefined;
}

/**
 * The activation this build's own start confirms: only while a switch is installing it as the target, and only
 * once the coordinator program this build forked answered with the version it was built as. A fork alone is no
 * evidence — a child that never started, hung or was built as another version leaves the switch without a receipt.
 */
export function facetReceipt(state: SwitchState, version: string, coordinator?: string): string | undefined {
	return coordinator === version ? switching(state, version) : undefined;
}
