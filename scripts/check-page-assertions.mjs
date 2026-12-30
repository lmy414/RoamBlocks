import { readFileSync } from "node:fs";
import { createRequire } from "node:module";

// 使用 Starter 锁定的 TypeScript 解析 TSX。只查直接传给相等断言的 DOM 查询，避免匹配注释或字符串。
const load = createRequire(
	new URL("../plugins/roamblocks-starter/package.json", import.meta.url),
);
const { API } = load("typescript/sync");
const {
	isCallExpression,
	isIdentifier,
	isNullLiteral,
	isPropertyAccessExpression,
} = load("typescript/ast");

function domQuery(node) {
	if (!isCallExpression(node) || !isPropertyAccessExpression(node.expression))
		return false;
	return /^(querySelector|getElementById|closest|queryBy\w+|getBy\w+)$/.test(
		node.expression.name.text,
	);
}

function unsafe(node) {
	if (!isCallExpression(node) || !isPropertyAccessExpression(node.expression))
		return false;
	const { expression, name } = node.expression;
	if (
		!isIdentifier(expression) ||
		expression.text !== "assert" ||
		!/^(?:equal|strictEqual|deepEqual|deepStrictEqual)$/.test(name.text)
	)
		return false;
	const [left, right] = node.arguments;
	return (
		left &&
		right &&
		((isNullLiteral(left) && domQuery(right)) ||
			(isNullLiteral(right) && domQuery(left)))
	);
}

export function checkPageAssertions(
	files,
	read = (file) => readFileSync(file, "utf8"),
) {
	if (!files.length) return;
	const api = new API();
	try {
		for (const file of files) {
			const parsed = api.createSourceFile(file, read(file));
			try {
				const visit = (node) => {
					if (unsafe(node)) {
						const { line } = parsed.sourceFile.getLineAndCharacterOfPosition(
							node.expression.end,
						);
						throw new Error(
							`${file}:${line + 1} 请等待页面更新后比较布尔值、数量或文本，避免断言展开 DOM`,
						);
					}
					node.forEachChild(visit);
				};
				visit(parsed.sourceFile);
			} finally {
				parsed.dispose();
			}
		}
	} finally {
		api.close();
	}
}
