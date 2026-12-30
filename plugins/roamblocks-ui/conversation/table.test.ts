import assert from "node:assert/strict";
import { it } from "node:test";
import { tableCsv, tableMarkdown } from "./table.ts";

it("按当前表格的列对齐和文本生成 Markdown，保留管道符、换行和空格", () => {
	const rows = [
		["列", "值", "说明"],
		["a|b", "甲\n乙", "路径\\文件"],
	];
	assert.equal(
		tableMarkdown(rows, ["start", "center", "end"]),
		"| 列 | 值 | 说明 |\n| --- | :---: | ---: |\n| a\\|b | 甲<br>乙 | 路径\\\\文件 |",
	);
	assert.equal(tableMarkdown([["A", "B"], ["1"]], []), "| A | B |\n| --- | --- |\n| 1 |  |");
	assert.throws(() => tableMarkdown([], []), /空表格/);
});

it("CSV 保护引号、换行、逗号和电子表格公式前缀，原始数据仍可用于复制", () => {
	const rows = [
		["值", "内容"],
		["甲,乙", '第一行\n"第二行"'],
		[" =SUM(A1)", "@客户"],
	];
	assert.equal(tableCsv(rows), '"值","内容"\r\n"甲,乙","第一行\n""第二行"""\r\n"\' =SUM(A1)","\'@客户"\r\n');
	assert.equal(tableMarkdown(rows, []).includes("|  =SUM(A1) | @客户 |"), true);
});
