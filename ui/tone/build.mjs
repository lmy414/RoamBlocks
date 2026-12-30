// Build only the ToneNote registry entries used by Bunny. See docs/本机发布.md.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { mkdirSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { join, resolve } from "node:path";
import { Scanner } from "@tailwindcss/oxide";
import postcss from "postcss";
import { compile } from "tailwindcss";

const here = import.meta.dirname;
const repo = resolve(here, "../..");
const starter = join(repo, "plugins/roamblocks-starter/node_modules");
const esbuild = createRequire(import.meta.url)(join(starter, "esbuild"));
const pin = "95cdb924accd12f6c476fc4a340bee9fd6238240";
const origin = resolve(
	process.argv.slice(2).find((arg) => arg !== "--check") ?? ".local/tonenote",
);
const build = join(here, "build");
const dist = join(repo, "plugins/roamblocks-home/dist");
const check = process.argv.includes("--check");
const read = (file) => readFileSync(file, "utf8").replaceAll("\r\n", "\n");
const git = (path) =>
	execFileSync("git", ["-C", origin, "show", `${pin}:${path}`], {
		encoding: "utf8",
	});
const brand = "registry/systems/brands/tone";
const components = {
	"ui/alert": "ToneAlert",
	"ui/badge": "ToneBadge",
	"ui/button": "ToneButton",
	"ui/card": "ToneCard",
	"ui/chat-message": "ToneChatMessage",
	"ui/checkbox": "ToneCheckbox",
	"ui/collapsible": "ToneCollapsible",
	"ui/input": "ToneInput",
	"ui/list-cell": "ToneListCell",
	"ui/spinner": "ToneSpinner",
	"ui/textarea": "ToneTextarea",
	"ui/timeline": "ToneTimeline",
	"empty-state": "ToneEmptyState",
};
const icons = [
	"ArrowLeft",
	"ArrowUp",
	"BookOpen",
	"ChevronDown",
	"CircleCheck",
	"CircleAlert",
	"Clock",
	"ClipboardCheck",
	"ClipboardList",
	"Copy",
	"Download",
	"FileText",
	"Folder",
	"FolderOpen",
	"GitBranch",
	"History",
	"Inbox",
	"Layers",
	"Menu",
	"MessageCircle",
	"Plus",
	"RotateCcw",
	"Search",
	"Send",
	"Undo2",
	"X",
];
const modules = [
	...Object.keys(components).map((m) => `${m}.tsx`),
	"cn.ts",
	"format.ts",
	"icons.tsx",
	"motion-tokens.ts",
	"runtime.tsx",
	"ui/copy-button.tsx",
	"ui/field.tsx",
	"ui/presence.tsx",
];
mkdirSync(join(build, "ui"), { recursive: true });
const inputs = [];
for (const file of modules) {
	let source = git(`${brand}/modules/${file}`);
	if (file === "ui/field.tsx") {
		// Input/Textarea only consume the two context hooks. The host does not expose Base Field.
		source = source
			.split("\n")
			.slice(0, 54)
			.filter((_, i) => i < 2 || i === 4 || i >= 7)
			.join("\n");
	}
	if (file === "ui/checkbox.tsx") {
		// Elanor forwards the host's Base Checkbox Root and Indicator. Never bundle a second Base UI.
		source = source.replace(
			'"@base-ui/react/checkbox"',
			'"@earendil-works/elanor-react"',
		);
	}
	if (file === "ui/list-cell.tsx") {
		// The upstream cell forwards these attributes to its div. Put them on its stretched action instead.
		source = source
			.replace(
				'"aria-label": ariaLabelProp,',
				'$&\n      "aria-expanded": expanded, "aria-current": current, "aria-controls": controls,',
			)
			.replaceAll(
				"aria-label={ariaLabelProp}",
				"$& aria-expanded={expanded} aria-current={current} aria-controls={controls}",
			);
	}
	writeFileSync(join(build, file), source);
	inputs.push({ content: source, extension: "tsx" });
}
const entry = [
	...Object.entries(components).map(
		([file, name]) => `export { ${name} } from "./${file}";`,
	),
	'export { TONE_ICON_STROKE, TONE_ICON_SIZES } from "./icons";',
	`export { LucideProvider, ${icons.join(", ")} } from "lucide-react";`,
].join("\n");
writeFileSync(join(build, "tone.ts"), entry);
const host = [
	"react",
	"react/jsx-runtime",
	"react-dom",
	"@earendil-works/elanor-react",
	"@base-ui/react/collapsible",
];
const bundle = await esbuild.build({
	absWorkingDir: here,
	entryPoints: ["build/tone.ts"],
	bundle: true,
	format: "esm",
	platform: "browser",
	jsx: "automatic",
	define: { "process.env.NODE_ENV": '"production"' },
	external: host,
	target: "es2022",
	write: false,
	minify: true,
	legalComments: "none",
	metafile: true,
});
for (const dep of Object.values(bundle.metafile.outputs)[0].imports) {
	assert(
		dep.kind === "import-statement" && host.includes(dep.path),
		`Unexpected dependency ${dep.path}`,
	);
}
assert(
	!Object.keys(bundle.metafile.inputs).some((file) =>
		/node_modules\/(react(-dom)?|@base-ui)\//.test(file),
	),
);

// Keep public prop types from the selected TSX files. No runtime package lookup in the installed plugin.
execFileSync(
	process.execPath,
	[join(starter, "typescript/bin/tsc"), "-p", here],
	{ cwd: here, stdio: "inherit" },
);
const declarations = Object.keys(components).map((name) => {
	const dts = read(join(build, "types", `${name}.d.ts`));
	return dts
		.replaceAll('import("react/jsx-runtime").JSX.Element', "React.JSX.Element")
		.replace(/^import .* from "(react|\.\.\/format)";\n/gm, "")
		.replace(/^export \{\};\n/gm, "")
		.replace(/^export declare (?:const|function) (\w+)/gm, (line, symbol) =>
			symbol === components[name] ? line : line.slice("export ".length),
		);
});
const types = `import type * as React from "react";
${read(join(build, "types/format.d.ts")).match(/^export type ToneLocale = .*;$/m)[0]}
${declarations.join("\n")}
export declare const TONE_ICON_STROKE: 1.5;
export declare const TONE_ICON_SIZES: Readonly<Record<"xs" | "sm" | "md" | "lg" | "xl", number>>;
type IconProps = { size?: number; strokeWidth?: number; absoluteStrokeWidth?: boolean; className?: string };
export declare const LucideProvider: React.ComponentType<React.PropsWithChildren<IconProps>>;
${icons.map((name) => `export declare const ${name}: React.ComponentType<IconProps & React.AriaAttributes>;`).join("\n")}
`;
assert(
	!types.includes('from "./') &&
		!types.includes('from "../') &&
		!types.includes('import("'),
	"Unexpected type dependency",
);

// Compile the registry's own utility classes without Tailwind Preflight or any document-wide theme selectors.
const scanner = new Scanner({ sources: [] });
const compiler = await compile(
	`${read(join(here, "node_modules/tailwindcss/theme.css"))}\n@tailwind utilities;`,
);
const utilities = compiler.build(scanner.scanFiles(inputs));
function rules(name, ...ranges) {
	const lines = git(`${brand}/styles/${name}.css`).split("\n");
	return ranges.map(([a, b]) => lines.slice(a - 1, b).join("\n")).join("\n");
}
const styles = postcss.parse(
	[
		rules("02-base-typography", [516, 518], [567, 617], [789, 828]),
		rules("02c-layout-utilities", [119, 137], [201, 203]),
		rules("04-controls-tactile", [10, 39], [312, 329], [354, 433], [447, 453]),
		rules("05-motion-transitions", [234, 242]),
		rules("06-prose-code", [171, 179]),
		git("packages/css/src/components/typography.css")
			.split("\n")
			.slice(52, 72)
			.join("\n"),
		utilities,
	]
		.join("\n")
		.replaceAll("--tw-", "--rb-tw-")
		.replaceAll("tone-spin ", "rb-tone-spin ")
		.replaceAll("tone-bevel-sheen)", "tone-bevel-sheen, none)"),
);
styles.walkRules((rule) => {
	if (rule.parent.name === "keyframes") return;
	if (rule.selector === ":root, :host") rule.selector = ":where(.scope)";
	else
		rule.selectors = rule.selectors.map((s) => `:where(.scope) :global ${s}`);
});
styles.walkAtRules("layer", (rule) => {
	if (rule.params === "properties") rule.params = "rb-tone-properties";
});
// Verify Home's local theme against the same pin as the bundle (MIT, THIRD_PARTY_LICENSES).
// styles/01-tokens.generated.css:6–73,512–556 and theme-engine.ts:55–61,126–144.
// Pi supplies state colours. Only canvas, ink and native fonts belong to this slice.
const tokens = postcss.parse(git(`${brand}/styles/01-tokens.generated.css`));
const home = postcss.parse(read(join(dist, "../home.module.css")));
function value(sheet, selector, prop) {
	const rule = sheet.nodes.find(
		(node) => node.type === "rule" && node.selectors.includes(selector),
	);
	const decl = rule?.nodes.find((node) => node.prop === prop);
	assert(decl, `Missing ${selector} ${prop}`);
	return decl.value.replace(/\s+/g, " ");
}
const scope = ":where(.home, .back)";
const dark = '[data-tone-mode="dark"]';
const systemDark = home.nodes.find(
	(node) =>
		node.name === "media" && node.params === "(prefers-color-scheme: dark)",
);
assert(systemDark);
for (const [sheet, selector, source] of [
	[home, scope, ":root"],
	[home, `:root[data-color-scheme="dark"] ${scope}`, dark],
	[systemDark, `:root:not([data-color-scheme]) ${scope}`, dark],
]) {
	for (const prop of ["color-scheme", "--tone-bg", "--tone-ink"]) {
		assert.equal(value(sheet, selector, prop), value(tokens, source, prop));
	}
}
const engine = git("packages/core/src/theme-engine.ts");
const system = ["TONE_LATIN_SANS_CORE", "TONE_OS_CJK_FALLBACK"].map(
	(name) => engine.match(new RegExp(`const ${name} =\\s*'([^']+)'`))[1],
);
assert.equal(
	value(home, `${scope}[data-tone-font="system"]`, "--tone-font-sans"),
	system.join(", "),
);
const css = styles.toString();
const checkCss = esbuild.transformSync(css, {
	loader: "local-css",
	logLevel: "silent",
});
assert.equal(checkCss.warnings.length, 0, checkCss.warnings[0]?.text);
// Include all packages that contributed runtime code, even when their imports are transitive.
const bundled = new Set(["tailwindcss"]);
for (const path of Object.keys(bundle.metafile.inputs)) {
	if (path.startsWith("build/")) continue;
	const match = path.match(/^node_modules\/((?:@[^/]+\/)?[^/]+)\//);
	assert(match, `Unexpected module location ${path}`);
	bundled.add(match[1]);
}
const notices = [git("LICENSE")];
for (const name of [...bundled].sort()) {
	const dir = join(here, "node_modules", name);
	const license = readdirSync(dir).find((f) => /^license(\.md)?$/i.test(f));
	notices.push(
		`${name} ${JSON.parse(read(join(dir, "package.json"))).version}\n${read(join(dir, license))}`,
	);
}
const banner = `/* ToneNote ${pin} · ui/tone/build.mjs · see THIRD_PARTY_LICENSES */\n`;
const files = {
	"tone.js": banner + bundle.outputFiles[0].text,
	"tone.d.ts": banner + types,
	"tone.module.css": banner + css,
	THIRD_PARTY_LICENSES: notices.join("\n\n"),
};
if (!check) mkdirSync(dist, { recursive: true });
for (const [name, content] of Object.entries(files)) {
	const path = join(dist, name);
	if (check) assert(read(path) === content, `Stale ${name}`);
	else writeFileSync(path, content);
}
console.log(
	"Tone UI",
	Object.keys(components).length,
	"components",
	createHash("sha256").update(JSON.stringify(files)).digest("hex"),
);
