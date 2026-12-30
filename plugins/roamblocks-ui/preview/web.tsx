import { defineFacet, Translations } from "@earendil-works/pi-roam/v1";
import { PersonIcon } from "@earendil-works/pi-roam/v1/web";
import { SessionParts, sidePart } from "@earendil-works/pi-roam/v1/web/transcript";
import { PreviewPane } from "./contract.web.ts";
import { previewPlugin } from "./plugin.ts";
import { Preview } from "./preview.tsx";

const title = "Tone UI 预览";
const messages = previewPlugin.messages({
	en: { title },
	"zh-Hans": { title },
});

export default defineFacet((_host, self) => {
	self.contribute(SessionParts, [
		sidePart({
			token: PreviewPane,
			title: messages.message("title"),
			icon: PersonIcon,
			component: Preview,
		}),
	]);
	self.contribute(Translations, messages.translations);
});
