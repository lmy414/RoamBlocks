import assert from "node:assert/strict";
import { it } from "node:test";
import { BACKGROUND_CONTEXT as ctx } from "@earendil-works/pi-roam/v1";
import { ids } from "@earendil-works/pi-roam/v1/testing";
import { pageStandIns } from "@earendil-works/pi-roam/v1/testing/page";
import { useRegistry } from "@earendil-works/pi-roam/v1/web";
import { SessionParts } from "@earendil-works/pi-roam/v1/web/transcript";
import styles from "./preview.module.css";
import { Preview, PreviewBoundary } from "./preview.tsx";
import web from "./web.tsx";

function setup(expectErrors?: string) {
	return pageStandIns(
		{
			tree: { workspace: ids.workspace("pi"), kind: ids.kind("pi.things.pi"), name: "Pi" },
			builtIns: ["things", "transcript", "mentions", "preferences"],
			facets: [{ name: "dev.roamblocks.tone-preview", facet: web }],
			expectErrors,
		},
		ctx,
	);
}

function RegisteredPreview() {
	const parts = useRegistry(SessionParts);
	const entry = parts?.find((part) => part.part === "dev.roamblocks.tone-preview.preview");
	if (entry?.slot !== "side" || entry.opens !== "menu") return null;
	return <Preview />;
}

it("侧栏注册后可切换三种布局，键盘选中长名字并保留选中项", async () => {
	const page = await setup();
	try {
		page.render(<RegisteredPreview />);
		const { screen, user } = page;
		const list = await screen.findByRole("list", { name: "示例 BOT 列表" });
		assert.equal(screen.getAllByRole("listitem").length, 4);
		assert.equal(list.className, styles.standard);
		assert.equal(screen.getByRole("button", { name: "A 标准" }).getAttribute("aria-pressed"), "true");
		const row = screen.getByRole("button", { name: /星河天文观测记录整理助手/ });
		row.focus();
		await user.keyboard("{Enter}");
		assert.equal(row.getAttribute("aria-pressed"), "true");
		assert.equal(screen.getByRole("button", { name: /松风/ }).getAttribute("aria-pressed"), "false");
		for (const [name, style] of [
			["B 紧凑", styles.compact],
			["C 双行", styles.twoLine],
			["A 标准", styles.standard],
		]) {
			const control = screen.getByRole("button", { name });
			await user.click(control);
			assert.equal(control.getAttribute("aria-pressed"), "true");
			assert.equal(list.className, style);
			assert.equal(row.getAttribute("aria-pressed"), "true");
		}
	} finally {
		await page.close(ctx);
	}
});

it("按名字和状态筛选，显示匹配数量，清空搜索后恢复选中项", async () => {
	const page = await setup();
	try {
		page.render(<Preview />);
		const { screen, user } = page;
		const search = await screen.findByRole("searchbox", { name: "搜索示例 BOT" });
		await user.type(search, "  青禾 ");
		assert.equal(screen.getAllByRole("listitem").length, 1);
		assert.equal(screen.getByRole("status", { name: "匹配数量" }).textContent?.trim().endsWith("1"), true);
		await user.click(screen.getByRole("button", { name: /青禾/ }));
		await user.clear(search);
		await user.type(search, "待确认");
		assert.equal(screen.getAllByRole("listitem").length, 1);
		assert.equal(screen.getByRole("button", { name: /白鹭/ }).getAttribute("aria-pressed"), "false");
		await user.type(search, "无");
		await screen.findByText("没有匹配的示例 BOT");
		assert.equal(screen.queryAllByRole("listitem").length, 0);
		await user.clear(search);
		assert.equal(screen.getAllByRole("listitem").length, 4);
		assert.equal(screen.getByRole("button", { name: /青禾/ }).getAttribute("aria-pressed"), "true");
	} finally {
		await page.close(ctx);
	}
});

it("子组件渲染失败时在面板内显示回退提示", async () => {
	const page = await setup("模拟预览组件渲染异常");
	function Broken(): never {
		throw new Error("预览测试");
	}
	try {
		page.render(
			<PreviewBoundary>
				<Broken />
			</PreviewBoundary>,
		);
		const alert = await page.screen.findByRole("alert");
		assert.match(alert.textContent ?? "", /预览加载失败/);
		assert.ok(page.errors.length > 0);
	} finally {
		await page.close(ctx);
	}
});
