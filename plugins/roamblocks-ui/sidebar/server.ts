import { defineFacet } from "@earendil-works/pi-roam/v1";
import { serveSelections } from "@earendil-works/pi-roam/v1/server";
import { Recent } from "./plugin.ts";

export default defineFacet((host) => {
	serveSelections(host, [Recent]);
});
