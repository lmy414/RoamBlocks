import assert from "node:assert/strict";
import { it } from "node:test";
import { BACKGROUND_CONTEXT as ctx, invalid } from "@earendil-works/pi-roam/v1";
import { InstructionsKind } from "@earendil-works/pi-roam/v1/prompt";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import { ids } from "@earendil-works/pi-roam/v1/testing";
import { pageStandIns, standIn, standInValue } from "@earendil-works/pi-roam/v1/testing/page";
import { waitFor } from "@testing-library/dom";
import { sections } from "./profile.ts";
import web, { LeadPanel } from "./web.tsx";

it("绑定、切换档案布局、返回总管", async () => {
	const session = ids.session("11111111-1111-7111-8111-111111111111");
	const other = ids.session("22222222-2222-7222-8222-222222222222");
	const thing = ids.thing("pref", InstructionsKind);
	const value = standInValue("只在总管显示");
	const page = await pageStandIns(
		{
			tree: {
				workspace: ids.workspace("pi"),
				kind: ids.kind("pi.things.pi"),
				name: "Pi",
				children: [session, other].map((workspace) => ({
					workspace,
					kind: SessionWorkspace.name,
					name: "会话",
					makes: [InstructionsKind.name],
					things:
						workspace === session
							? [{ thing, kind: InstructionsKind.name, name: "总管·偏好", ticks: ["read", "edit"] }]
							: [],
				})),
			},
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
			serve: [standIn(InstructionsKind, ({ self }) => ({ text: () => value.watch(self), set: async () => null }))],
			answers(call) {
				if (call.method === "makeThing") throw invalid("args", "不可创建");
			},
			address: `/w/${other}`,
		},
		ctx,
	);
	try {
		page.render(
			<>
				<LeadPanel session={session} />
				<LeadPanel session={other} />
			</>,
		);
		const get = (sel: string) =>
			waitFor(() => {
				const el = document.querySelector<HTMLElement>(sel);
				assert.ok(el, `${sel}: ${document.body.textContent?.slice(0, 130)}`);
				return el;
			});
		const click = async (sel: string) => page.user.click(await get(sel));
		await click("[data-lead-bind]");
		await get("[data-lead-view=A]");
		await page.screen.findByText("只在总管显示");
		assert.equal(document.querySelectorAll("[data-lead-create]").length, 3);
		await click("[data-lead-layout=B]");
		await click("[data-lead-view=B] summary");
		await get("[data-lead-view=B] details[open]");
		await click("[data-lead-layout=C]");
		await get("[data-lead-view=C] section");
		await click("[data-lead-layout=A]");
		assert.equal(page.log.calls.length, 0);
		await click('[data-lead-create="总管·人格"]');
		await get("[data-error-line]");
		const sent = page.log.calls.filter((call) => call.method === "makeThing");
		assert.equal(sent.length, 1);
		assert.equal(sent[0].params.workspace, session);
		assert.deepEqual(sent[0].args, {
			kind: InstructionsKind.name,
			name: sections[0].name,
			input: { text: sections[0].text },
		});
		assert.equal(document.querySelectorAll("[data-lead-create]").length, 3);
		await click("[data-lead-return]");
		await waitFor(() => assert.ok(page.history.url.includes(session), page.history.url));
		assert.deepEqual(page.errors, []);
	} finally {
		await page.close(ctx);
	}
});
