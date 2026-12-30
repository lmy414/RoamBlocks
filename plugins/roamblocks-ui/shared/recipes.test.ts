import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { recipeClass } from "./class-name.ts";
import { recipeNames } from "./recipe-names.ts";

const css = readFileSync(new URL("./recipes.module.css", import.meta.url), "utf8").replaceAll("\r\n", "\n");
const tokens = readFileSync(new URL("./controls.module.css", import.meta.url), "utf8");
const official = css.split("/* RoamBlocks desktop density */")[0]!;

// Each recipe needs its own base rule. A reference in a state selector alone
// can export a CSS module class even when the component has lost its styling.
const required = {
	btn: "min-height",
	input: "min-height",
	textarea: "resize",
	badge: "border",
	avatar: "overflow",
	separator: "background-color",
	kbd: "font-family",
	breadcrumb: "flex-wrap",
	"list-cell": "align-items",
	"table-wrap": "overflow-x",
	table: "border-collapse",
	"code-block": "font-family",
	segmented: "isolation",
	"segmented-item": "cursor",
	"menu-content": "box-shadow",
	"menu-item": "cursor",
	tabs: "flex-direction",
	"tabs-list": "overflow-x",
	"tabs-trigger": "cursor",
	"tabs-panel": "color",
	accordion: "flex-direction",
	"accordion-item": "border-bottom",
	"accordion-trigger": "cursor",
	"accordion-panel": "padding-bottom",
	checkbox: "cursor",
	"checkbox-box": "border",
	"select-trigger": "min-height",
	"select-chevron": "transition",
	"select-content": "box-shadow",
	"select-item": "cursor",
	"scroll-area": "overflow",
	"dialog-content": "max-height",
	"dialog-header": "display",
	"dialog-title": "font-weight",
	"dialog-body": "line-height",
	"dialog-footer": "justify-content",
	"popover-content": "background-color",
	"tooltip-content": "font-size",
	meter: "overflow",
	"meter-bar": "transform-origin",
	"empty-state": "text-align",
	"empty-state-title": "font-weight",
	"empty-state-actions": "display",
	card: "background-color",
};

test("官方配方有独立基础规则，节点同时带作用域和调用方的类", () => {
	const rules = new Map<string, string>();
	for (const match of official.matchAll(/^\.tone-([\w-]+) \{\n([^}]+)\}/gm)) {
		const name = match[1]!;
		rules.set(name, (rules.get(name) ?? "") + match[2]);
	}
	assert.deepEqual(recipeNames, new Set(rules.keys()));
	const modules = Object.fromEntries([...rules.keys()].map((name) => [`tone-${name}`, `recipe_${name}`]));
	for (const [name, property] of Object.entries(required)) {
		assert.ok(rules.get(name)?.includes(`\t${property}:`), name);
		assert.equal(recipeClass("controls_scope", modules, name, "local"), `controls_scope recipe_${name} local`);
	}
	assert.equal(recipeClass("controls_scope", modules, "btn"), "controls_scope recipe_btn");
	assert.equal(recipeClass("controls_scope", modules, "missing", "local"), "controls_scope local");
	assert.equal(recipeClass("controls_scope", modules, "btn other"), "controls_scope");
});

test("Pi 的 CSS 模块代理返回官方类，旧名和继承属性回退到作用域", () => {
	const modules = new Proxy<Record<string, string>>(
		{},
		{
			get: (_styles, name) => (typeof name === "string" ? name : undefined),
		},
	);
	for (const name of Object.keys(required)) {
		assert.equal(recipeClass("scope", modules, name, "local"), `scope tone-${name} local`);
	}
	for (const name of ["tone-btn", "button", "progress", "constructor", "__proto__", "toString", "btn other"]) {
		assert.equal(recipeClass("scope", modules, name, "local"), "scope local");
	}
	const inherited = Object.create({ "tone-btn": "forged" });
	assert.equal(recipeClass("scope", inherited, "btn"), "scope");
	assert.equal(recipeClass("scope", {}, "btn"), "scope");
});

test("保留交互状态和可访问性规则，样式只作用于组件", () => {
	for (const selector of [
		".tone-btn:focus-visible",
		".tone-input[aria-invalid",
		".tone-textarea:disabled",
		".tone-tabs-panel[hidden]",
		".tone-tabs-trigger:is(",
		".tone-segmented-item:is(",
		".tone-select-item[aria-selected",
		".tone-checkbox-box[aria-checked",
		".tone-list-cell[data-selected",
		".tone-dialog-content[data-state",
		".tone-table tbody tr:last-child",
		"(pointer: coarse)",
		"(prefers-reduced-motion: reduce)",
	]) {
		assert.ok(official.includes(selector), selector);
	}
	assert.match(official, /MIT License/i);
	assert.doesNotMatch(css, /corner-shape:|@import|@font-face|^(:root|html|body|\*)\s*\{/m);
	assert.match(css, /:where\(html\[data-rb-layout\]\)/);
	assert.match(tokens, /:where\(\.scope\)/);
	for (const layout of ["B", "C"]) assert.ok(tokens.includes(`[data-rb-layout="${layout}"]`));
});

test("配方引用的变量在共享作用域或组件自身有定义", () => {
	const definitions = new Set([...`${css}\n${tokens}`.matchAll(/(--[\w-]+):/g)].map((match) => match[1]));
	for (const match of css.matchAll(/var\((--[\w-]+)/g)) {
		assert.ok(definitions.has(match[1]), match[1]);
	}
});
