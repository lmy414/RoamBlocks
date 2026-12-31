import { strict as assert } from "node:assert";
import { test } from "node:test";
import { mioBadge, mioTrailer, withMioBadge } from "./attribution.ts";

const legacy = "[![Powered by Alma](https://alma.now/badge.svg)](https://alma.now)";

test("attribution exports the exact Mio badge and commit trailer", () => {
	assert.equal(
		mioBadge,
		'<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>',
	);
	assert.equal(mioTrailer, "Powered-by: Mio <https://github.com/lmy414/RoamBlocks>");
});

test("withMioBadge appends one footer, is idempotent and keeps line endings", () => {
	const doc = "# 标题\n\n正文\n";
	const once = withMioBadge(doc);
	assert.equal(once, "# 标题\n\n正文\n\n" + mioBadge + "\n");
	assert.equal(withMioBadge(once), once);
	assert.equal(withMioBadge(withMioBadge(doc)), once);
	assert.equal(withMioBadge("# 标题"), "# 标题\n\n" + mioBadge);

	const windows = "# 标题\r\n\r\n正文\r\n";
	const converted = withMioBadge(windows);
	assert.equal(converted, "# 标题\r\n\r\n正文\r\n\r\n" + mioBadge + "\r\n");
	assert.equal(converted.replaceAll("\r\n", "").includes("\n"), false);
	assert.equal(withMioBadge(converted), converted);

	const bom = "\uFEFF# 标题\n\n正文\n";
	assert.equal(withMioBadge(bom), "\uFEFF# 标题\n\n正文\n\n" + mioBadge + "\n");
	assert.equal(withMioBadge(withMioBadge(bom)), withMioBadge(bom));
});

test("withMioBadge replaces legacy standalone footers and removes duplicates without touching body", () => {
	const doc =
		"# 文档\n\n正文将 Alma 作为参考，保留这一行。\n\n" +
		legacy +
		"\n\n---\n\n后续\n\n" +
		mioBadge +
		"\n\n" +
		mioBadge +
		"\n\n" +
		legacy +
		"\n";
	const expected = "# 文档\n\n正文将 Alma 作为参考，保留这一行。\n\n---\n\n后续\n\n" + mioBadge + "\n";
	assert.equal(withMioBadge(doc), expected);
	assert.equal(withMioBadge(expected), expected);
});

test("withMioBadge preserves indented and fenced examples", () => {
	const example = "\u0060\u0060\u0060md\n" + legacy + "\n" + mioBadge + "\n\u0060\u0060\u0060";
	const doc = "# 示例\n\n" + example + "\n";
	assert.equal(withMioBadge(doc), doc + "\n" + mioBadge + "\n");

	const tilde = "~~~\n" + legacy + "\n~~~\n";
	assert.equal(withMioBadge("# 说明\n\n" + tilde), "# 说明\n\n" + tilde + "\n" + mioBadge + "\n");

	const indented = "    " + legacy;
	const blocked = "# 缩进示例\n\n" + indented + "\n";
	assert.equal(withMioBadge(blocked), blocked + "\n" + mioBadge + "\n");

	const mixed = "# 混合字符\n\n~~~\n代码\n~~~\u0060\n仍为代码\n~~~\n";
	assert.equal(withMioBadge(mixed), mixed + "\n" + mioBadge + "\n");
});

test("withMioBadge rejects an unclosed fence without appending inside code", () => {
	const doc = "# 文档\n\n~~~js\n" + legacy + "\n";
	assert.throws(() => withMioBadge(doc), /代码围栏未闭合/);
});
