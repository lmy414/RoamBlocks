export const mioBadge =
	'<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>';
export const mioTrailer = "Powered-by: Mio <https://github.com/lmy414/RoamBlocks>";
const almaBadge = "[![Powered by Alma](https://alma.now/badge.svg)](https://alma.now)";

function footer(line: string) {
	const text = line.trimEnd();
	return text === mioBadge || text === almaBadge;
}

function openingFence(line: string) {
	const match = /^ {0,3}([`]{3,}|~{3,})(.*)$/.exec(line);
	if (!match || (match[1][0] === "`" && match[2].includes("`"))) return;
	return { char: match[1][0], size: match[1].length };
}

function closingFence(line: string, fence: { char: string; size: number }) {
	const match = /^ {0,3}(`{3,}|~{3,})[ \t]*$/.exec(line);
	return !!match && match[1][0] === fence.char && match[1].length >= fence.size;
}

export function withMioBadge(text: string): string {
	const bom = text.startsWith("\uFEFF") ? "\uFEFF" : "";
	const source = bom ? text.slice(1) : text;
	const eol = source.includes("\r\n") ? "\r\n" : "\n";
	const trailing = source.endsWith("\n");
	const body: string[] = [];
	let fence: { char: string; size: number } | undefined;
	let skipBlank = false;
	for (const line of source.split(/\r\n|\n/)) {
		if (fence) {
			body.push(line);
			if (closingFence(line, fence)) fence = undefined;
			continue;
		}
		const open = openingFence(line);
		if (open) {
			fence = open;
			body.push(line);
			continue;
		}
		if (footer(line)) {
			if (body.at(-1)?.trim() === "") skipBlank = true;
			continue;
		}
		if (skipBlank) {
			skipBlank = false;
			if (!line.trim()) continue;
		}
		body.push(line);
	}
	if (fence) throw Error("Markdown 代码围栏未闭合");
	while (body.length && !body[body.length - 1].trim()) body.pop();
	const lines = body.length ? [...body, "", mioBadge] : [mioBadge];
	return bom + lines.join(eol) + (trailing ? eol : "");
}
