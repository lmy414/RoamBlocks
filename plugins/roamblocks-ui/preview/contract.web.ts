import { plugin } from "@earendil-works/pi-roam/v1/web";
import { previewPlugin } from "./plugin.ts";

export const PreviewPane = plugin(previewPlugin.name).sidePart<undefined>("preview");
