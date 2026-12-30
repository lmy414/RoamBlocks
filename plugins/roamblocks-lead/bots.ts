// A BOT is a session the person keeps as one: their own mark on a session, beside Pi's own pin. The server serves
// the mark and the Selection of the sessions marked; the page lists them and sets the mark from a rail row's menu.
// Nothing here is a second store: the mark is Pi's, on the session's own row.

import { bool, marked } from "@earendil-works/pi-roam/v1";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import { leadPlugin } from "./plugin.ts";

/** Whether the person keeps this session as a BOT (`dev.roamblocks.lead.bot`); nothing stored is no BOT. */
export const Bot = leadPlugin.mark("bot", bool(), false);

/** The sessions anywhere below a workspace the person keeps as BOTs, the newest activity first. */
export const Bots = leadPlugin.selection("bots", {
	kinds: [SessionWorkspace],
	depth: "below",
	where: marked(Bot, true),
	sort: [{ by: "touchedAt", dir: "desc" }],
});
