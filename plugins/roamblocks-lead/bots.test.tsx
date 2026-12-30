import assert from "node:assert/strict";
import { it } from "node:test";
import { type Context, BACKGROUND_CONTEXT as ctx, type EpochMs, type WorkspaceId } from "@earendil-works/pi-roam/v1";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import { ids } from "@earendil-works/pi-roam/v1/testing";
import { pageStandIns } from "@earendil-works/pi-roam/v1/testing/page";
import { componentOf, useAction, useRegistry } from "@earendil-works/pi-roam/v1/web";
import {
	CodingRailActions,
	type RailAction,
	type RailModel,
	type RailRow,
} from "@earendil-works/pi-roam/v1/web/coding";
import { waitFor } from "@testing-library/dom";
import { BotsList as BotsListView } from "../roamblocks-shell/bots.tsx";
import { BotsList } from "./assistant.tsx";
import { Bot, Bots } from "./bots.ts";
import web, { BotMarksHold, BotsSection } from "./web.tsx";

const pi = ids.workspace("pi");
const kept = ids.session("11111111-1111-7111-8111-111111111111");
const other = ids.session("22222222-2222-7222-8222-222222222222");

/** The rail's model as the BOT list reads it: the link, the press, the selection and a place's name. */
const model = {
	linkOf: (row: RailRow) => `/w/${row.kind === "workspace" ? row.workspace : ""}`,
	press: () => {},
	state: { useSelected: () => false },
	source: { useName: (workspace: WorkspaceId) => ({ kind: "ready", value: workspace === pi ? "Pi" : "项目" }) },
} as unknown as RailModel;

function rowOf(session: WorkspaceId, marks: Record<string, boolean> = {}): RailRow {
	return {
		kind: "workspace",
		workspace: session,
		workspaceKind: SessionWorkspace.name,
		name: "会话",
		path: [pi, session],
		presence: { kind: "present", touchedAt: 1 as EpochMs, attention: "none", summary: null, marks },
		access: undefined,
	};
}

it("列出已标记的会话，打开它的文件，行菜单设置和取消标记", async () => {
	const page = await pageStandIns(
		{
			tree: {
				workspace: pi,
				kind: ids.kind("pi.things.pi"),
				name: "Pi",
				children: [kept, other].map((workspace) => ({
					workspace,
					kind: SessionWorkspace.name,
					name: workspace === kept ? "研究" : "日常",
				})),
			},
			selections: [{ selection: Bots, workspace: pi, rows: [kept] }],
			builtIns: [
				"things",
				"transcript",
				"mentions",
				"preferences",
				"coding",
				"chrome",
				"commands",
				"layout",
				"sessions",
			],
			facets: [{ name: "dev.roamblocks.lead", facet: web }],
			components: [componentOf(BotsList, BotsListView)],
			address: `/w/${other}`,
		},
		ctx,
	);
	let actions: readonly RailAction[] = [];
	let run: ((fn: (context: Context) => Promise<unknown>) => Promise<unknown>) | undefined;
	function Probe() {
		actions = useRegistry(CodingRailActions) ?? [];
		run = useAction().run;
		return null;
	}
	try {
		page.render(
			<>
				<BotMarksHold />
				<BotsSection root={pi} model={model} />
				<BotsSection root={other} model={model} />
				<Probe />
			</>,
		);
		const get = (selector: string) =>
			waitFor(() => {
				const element = document.querySelector<HTMLElement>(selector);
				assert.ok(element, `${selector}: ${document.body.textContent?.slice(0, 130)}`);
				return element;
			});
		const row = await get(`[data-rb-bot="${kept}"]`);
		assert.match(row.textContent ?? "", /研究/);
		assert.match(row.textContent ?? "", /Pi/);
		assert.equal(row.querySelector("a")?.getAttribute("href"), `/w/${kept}`);
		assert.equal(document.querySelectorAll("[data-rb-bot]").length, 1);
		assert.match((await get("[data-rb-bots-empty]")).textContent ?? "", /还没有 BOT/);
		assert.equal(page.log.calls.length, 0);

		await page.user.click(await get("[data-rb-bot-files]"));
		await waitFor(() => assert.match(page.history.url, /pi\.files\.pane/, page.history.url));

		const mark = actions.find((action) => action.id === "dev.roamblocks.lead.mark-bot");
		const unmark = actions.find((action) => action.id === "dev.roamblocks.lead.unmark-bot");
		assert.ok(mark && unmark && run, `actions: ${actions.map((action) => action.id).join(", ")}`);
		assert.equal(mark.appliesTo?.(rowOf(other)), true);
		assert.equal(mark.appliesTo?.(rowOf(kept, { [Bot.name]: true })), false);
		assert.equal(unmark.appliesTo?.(rowOf(other)), false);
		assert.equal(unmark.appliesTo?.(rowOf(kept, { [Bot.name]: true })), true);
		await run((context) => mark.run(rowOf(other), context, { open: () => {} }));
		const sent = page.log.calls.filter((call) => call.method === "set");
		assert.equal(sent.length, 1);
		assert.deepEqual(sent[0].args, { workspace: other, row: other, mark: Bot.name, value: true });
		await run((context) => unmark.run(rowOf(kept, { [Bot.name]: true }), context, { open: () => {} }));
		assert.deepEqual(page.log.calls.filter((call) => call.method === "set")[1].args, {
			workspace: kept,
			row: kept,
			mark: Bot.name,
			value: false,
		});
		assert.deepEqual(page.errors, []);
	} finally {
		await page.close(ctx);
	}
});
