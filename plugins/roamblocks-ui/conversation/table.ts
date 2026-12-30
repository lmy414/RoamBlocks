export type TableRow = readonly string[];

function markdownCell(value: string) {
	return value
		.replaceAll("\\", "\\\\")
		.replaceAll("|", "\\|")
		.replace(/\r\n?|\n/g, "<br>");
}

/** 只导出当前表格。没有表头的 HTML 表格沿用首行作为 Markdown 表头。 */
export function tableMarkdown(rows: readonly TableRow[], alignment: readonly string[]) {
	const width = rows.reduce((max, row) => Math.max(max, row.length), 0);
	if (!width) throw new Error("空表格");
	const lines = rows.map((row) => Array.from({ length: width }, (_, index) => markdownCell(row[index] ?? "")));
	const divider = Array.from({ length: width }, (_, index) => {
		switch (alignment[index]) {
			case "center":
				return ":---:";
			case "right":
			case "end":
				return "---:";
			default:
				return "---";
		}
	});
	lines.splice(1, 0, divider);
	return lines.map((row) => `| ${row.join(" | ")} |`).join("\n");
}

export function tableCsv(rows: readonly TableRow[]) {
	const lines = rows
		.map((row) =>
			row
				.map((value) => {
					// CSV 的引号只负责分隔字段。电子表格会把公式前缀当作可执行内容。
					const text = /^[\s\p{Cc}]*[=+@-]/u.test(value) ? `'${value}` : value;
					return `"${text.replaceAll('"', '""')}"`;
				})
				.join(","),
		)
		.join("\r\n");
	return `${lines}\r\n`;
}
