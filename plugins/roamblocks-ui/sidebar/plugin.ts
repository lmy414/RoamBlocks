import { plugin } from "@earendil-works/pi-roam/v1";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";

export const navigation = plugin("dev.roamblocks.navigation");

// Pi scopes this live list to the reader and the current rail root.
export const Recent = navigation.selection("recent", {
	kinds: [SessionWorkspace],
	depth: "below",
	sort: [{ by: "touchedAt", dir: "desc" }],
});
