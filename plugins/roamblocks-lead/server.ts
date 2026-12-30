// The plugin's server facet: the BOT mark and the Selection of the sessions marked, declared for as long as the
// plugin is installed. Nothing else of the plugin runs here.

import { defineFacet } from "@earendil-works/pi-roam/v1";
import { serveMarks, serveSelections } from "@earendil-works/pi-roam/v1/server";
import { Bot, Bots } from "./bots.ts";

export default defineFacet((host) => {
	serveMarks(host, [Bot]);
	serveSelections(host, [Bots]);
});
