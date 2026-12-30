import assert from "node:assert/strict";
import { it } from "node:test";
import type { PaneId } from "@earendil-works/pi-roam/v1/web/layout";
import { hasMoreUnread, leadPart, selectQuickPanels, stepsPart } from "./quick-panels.ts";

const common = ["pi.files.pane", "pi.terminals.pane", "pi.vcs.changes", "dev.roamblocks.bunny.desk"];
const all = [...common, leadPart, stepsPart];

function choose(available: string[], opened: string[], unread: string[] = []) {
	const views = opened.map((part) => ({ pane: `side:${part}` as PaneId, unseen: unread.includes(part) }));
	const candidates = available.map((part) => ({
		part,
		view: views.find((view) => view.pane === `side:${part}`),
	}));
	const quick = selectQuickPanels(candidates);
	return { parts: quick.map(({ part }) => part), moreUnread: hasMoreUnread(views, quick) };
}

it("步骤尚未打开，五个常用入口保留档案", () => {
	assert.deepEqual(choose([...common, leadPart], []), { parts: [...common, leadPart], moreUnread: false });
});

it("六项可用，档案尚未打开，未读步骤留在浮轨", () => {
	assert.deepEqual(choose(all, [stepsPart], [stepsPart]), { parts: [...common, stepsPart], moreUnread: false });
});

it("六项可用，步骤和档案均已打开，步骤未读提示转到更多视图", () => {
	assert.deepEqual(choose(all, [stepsPart, leadPart], [stepsPart]), {
		parts: [...common, leadPart],
		moreUnread: true,
	});
});

it("六项可用，切回步骤后仍保留档案，已读提示消失", () => {
	assert.deepEqual(choose(all, [leadPart, stepsPart]), { parts: [...common, leadPart], moreUnread: false });
});

it("六项可用，常用面板也已打开时位置固定，其他未读标签仍显示提醒", () => {
	const other = "pi.subagents.pane/2";
	assert.deepEqual(choose(all, [...common, leadPart, stepsPart, other], [other]), {
		parts: [...common, leadPart],
		moreUnread: true,
	});
});

it("六项可用，另一个常用标签未读时保留原位且不重复提醒", () => {
	assert.deepEqual(choose(all, [common[0], leadPart, stepsPart], [common[0]]), {
		parts: [...common, leadPart],
		moreUnread: false,
	});
});

it("六项可用，关闭档案后步骤回到第五位", () => {
	assert.deepEqual(choose(all, [...common, stepsPart]), { parts: [...common, stepsPart], moreUnread: false });
});

it("权限较少时保留现有入口，步骤与档案可以同时显示", () => {
	const available = [common[0], leadPart, stepsPart];
	assert.deepEqual(choose(available, [leadPart, stepsPart]), { parts: available, moreUnread: false });
});
