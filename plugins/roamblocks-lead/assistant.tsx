import type { SelectionRow, WorkspaceId } from "@earendil-works/pi-roam/v1";
import { plugin } from "@earendil-works/pi-roam/v1/web";
import type { RailModel } from "@earendil-works/pi-roam/v1/web/coding";

// Optional presentation slots. Pi matches tokens by name, not module identity.
const ui = plugin("dev.roamblocks.shell");
export const AssistantEntry = ui.component<{ bound: boolean; open: () => void; manage: () => void }>("assistant-entry");
export const AssistantWelcome = ui.component<Record<string, never>>("assistant-welcome");
/** The BOTs of the rail: their rows as the interface plugin draws them; `state` as the Selection's list answers. */
export const BotsList = ui.component<{
	readonly model: RailModel;
	readonly bots: readonly SelectionRow<WorkspaceId>[];
	readonly state: "loading" | "unavailable" | "failed" | "ready";
}>("bots-list");
