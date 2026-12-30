import assert from "node:assert/strict";
import test from "node:test";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import { Bot, Bots } from "./bots.ts";

test("BOT 是会话上的个人标记，不另建存储", () => {
	assert.equal(Bot.name, "dev.roamblocks.lead.bot");
	assert.equal(Bot.fallback, false);
	assert.equal(Bots.name, "dev.roamblocks.lead.bots");
	assert.deepEqual(Bots.spec.rows, { kind: "kinds", kinds: [SessionWorkspace.name] });
	assert.equal(Bots.spec.depth, "below");
	assert.deepEqual(Bots.spec.where, { op: "mine", mark: Bot.name, value: true });
	assert.deepEqual(Bots.spec.sort, [{ by: "touchedAt", dir: "desc" }]);
});
