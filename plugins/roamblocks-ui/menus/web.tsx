import { defineFacet, Translations } from "@earendil-works/pi-roam/v1";
import { Components, componentOf, pageHold } from "@earendil-works/pi-roam/v1/web";
import { CommandGroup, CommandResultContent } from "@earendil-works/pi-roam/v1/web/commands";
import { PreferenceChoice } from "@earendil-works/pi-roam/v1/web/preferences";
import { Component, type ReactNode, useLayoutEffect, useState } from "react";
import { messages, ResultContent, ResultGroup } from "./commands.tsx";
import { app, bindHost } from "./host.ts";
import { InboxFind } from "./inbox.tsx";
import { keyFor } from "./match.ts";
import { PreferenceRow } from "./preference.tsx";
import { SearchTools } from "./search.tsx";
import { SectionIndex } from "./settings.tsx";

export default defineFacet((_host, self) => {
	self.contribute(Translations, messages.translations);
	self.contribute(Components, [
		componentOf(CommandGroup, ResultGroup, { replaces: true }),
		componentOf(CommandResultContent, ResultContent, { replaces: true }),
		componentOf(PreferenceChoice, PreferenceRow, { replaces: true }),
	]);
	pageHold(self, Menus);
});

class Guard extends Component<{ children: ReactNode }, { failed: boolean }> {
	state = { failed: false };

	static getDerivedStateFromError() {
		return { failed: true };
	}

	render() {
		return this.state.failed ? null : this.props.children;
	}
}

function Menus() {
	return (
		<Guard>
			<Surfaces />
		</Guard>
	);
}

const face =
	"main :is([data-coding-hosted-settings], [data-coding-place-settings]) [data-things-settings] > [data-things-workspace-settings]";
const watch =
	"[data-coding-app], [data-things-workspace-settings], [data-coding-inbox-list], [data-command-menu], [data-providers-models], [data-command-menu] > form[role=search]";
const initial = {
	coding: null as Element | null,
	faces: [] as HTMLElement[],
	lists: [] as HTMLElement[],
	forms: [] as HTMLElement[],
	models: [] as HTMLElement[],
};

function Surfaces() {
	const [{ coding, faces, lists, forms, models }, setSurfaces] = useState(initial);
	const [failed, setFailed] = useState(false);

	useLayoutEffect(() => {
		const update = () => {
			const coding = document.querySelector(app);
			if (!coding) return setSurfaces(initial);
			setSurfaces({
				coding,
				faces: [...coding.querySelectorAll<HTMLElement>(face)],
				lists: [...coding.querySelectorAll<HTMLElement>("main [data-coding-inbox] [data-coding-inbox-list]")],
				forms: [...document.querySelectorAll<HTMLElement>("[data-command-menu] > form[role=search]")].filter(
					(form) => !form.closest(".shell-side"),
				),
				models: [...document.querySelectorAll<HTMLElement>("[data-providers-models]")].filter(
					(model) => !model.closest(".shell-side"),
				),
			});
		};
		const observer = new MutationObserver((records) => {
			try {
				// 流式消息与普通弹层开合无需扫描页面。
				for (const record of records) {
					for (const node of [...record.addedNodes, ...record.removedNodes]) {
						if (node instanceof Element && (node.matches(watch) || node.querySelector(watch))) {
							update();
							return;
						}
					}
				}
			} catch {
				observer.disconnect();
				setFailed(true);
			}
		});
		update();
		observer.observe(document.body, { childList: true, subtree: true });
		return () => observer.disconnect();
	}, []);

	useLayoutEffect(() => {
		if (!coding || failed) return;
		const unbind = bindHost(coding, () => setFailed(true));
		const root = document.documentElement;
		const previous = root.dataset.rbMenus;
		root.dataset.rbMenus = "";
		return () => {
			unbind();
			if (root.dataset.rbMenus !== "") return;
			if (previous === undefined) delete root.dataset.rbMenus;
			else root.dataset.rbMenus = previous;
		};
	}, [coding, failed]);

	if (failed) return null;
	return (
		<>
			{faces.map((target) => (
				<SectionIndex key={keyFor(target)} target={target} />
			))}
			{lists.map((list) => (
				<InboxFind key={keyFor(list)} list={list} />
			))}
			{forms.map((form) => (
				<SearchTools key={keyFor(form)} target={form} model={false} />
			))}
			{models.map((model) => (
				<SearchTools key={keyFor(model)} target={model} model />
			))}
		</>
	);
}
