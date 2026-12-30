// Tone UI 1.3.0, browser.mjs and app-shell.tsx (hidden md:flex).
// Standalone React uses browser.css. Pi's unlayered .hidden wins over md:flex,
// and .tone-app's bare HTML rules would add button chrome to navigation rows.
import type { ReactNode } from "react";
import {
	LucideProvider,
	TONE_ICON_SIZES,
	TONE_ICON_STROKE,
} from "../../../plugins/roamblocks-home/dist/tone.js";
import { ToneMotionRoot } from "./motion-root";

// Tone UI 1.3.0 (9fe8c8befb601248), /r/tone/{app-shell,sidebar-nav,avatar,reasoning-panel,presence,utils}.json.
// Use the existing spinner and icon constants, keep the panel's own disclosure behavior.
export {
	ToneReasoningPanel,
	type ToneReasoningPanelProps,
} from "./reasoning-panel";
export { ToneAppShell, type ToneAppShellProps } from "./app-shell";
export {
	ToneSidebarNav,
	type ToneSidebarNavGroup,
	type ToneSidebarNavItem,
} from "./sidebar-nav";
export { ToneAvatar } from "./avatar";
export { useToneIsMobile } from "./tone-runtime";

export function ToneRoot({ children }: { children: ReactNode }) {
	return (
		<ToneMotionRoot>
			<LucideProvider
				size={TONE_ICON_SIZES.md}
				strokeWidth={TONE_ICON_STROKE}
				absoluteStrokeWidth
			>
				{children}
			</LucideProvider>
		</ToneMotionRoot>
	);
}
