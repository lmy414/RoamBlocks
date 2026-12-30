import { plugin, usePageSlot } from "@earendil-works/pi-roam/v1/web";

const ui = plugin("dev.roamblocks.shell");

export const variants = ["A", "B", "C"] as const;
export type Variant = (typeof variants)[number];

// The old B/C values chose a different sidebar width. Keep that slot untouched.
export const labels: Record<Variant, string> = { A: "头像", B: "紧凑", C: "双行" };

const layout = ui.pageSlot<Variant>("contacts-layout", {
	initial: "A",
	stored: { version: 1, parse: (value) => variants.find((item) => item === value) },
});

/** The candidate layout showing, and the choice. */
export function useContactsLayout() {
	return usePageSlot(layout);
}

const tree = ui.pageSlot<boolean>("tree-open", {
	initial: true,
	stored: { version: 1, parse: (value) => value !== false },
});

/** Whether the rail's own tree shows under its toggle, and the choice. */
export function useTreeOpen() {
	return usePageSlot(tree);
}
