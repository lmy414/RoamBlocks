// Tone UI v1.3.0 · 9fe8c8befb601248 · https://tonenote.chendahuang.com
// /packs/tone/{tone,tailwind-v4}.css and /r/tone/{fonts,motion,motion-root,runtime}.json.
// Browser only. Keep the global reset and fonts outside the Pi plugin bundle.
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { build } from "../../plugins/roamblocks-starter/node_modules/esbuild/lib/main.js";
import { compile } from "tailwindcss";
import { Scanner } from "@tailwindcss/oxide";

const here = import.meta.dirname;
const read = (path) => readFileSync(join(here, path), "utf8");
const compiler = await compile([
	read("node_modules/tailwindcss/theme.css"),
	read("styles/tailwind-v4.css"),
	"@tailwind utilities;",
].join("\n"));
const scanner = new Scanner({ sources: [] });
const utilities = compiler.build(scanner.scanFiles([
	{ content: read("../../plugins/roamblocks-home/dist/tone.js"), extension: "js" },
	...readdirSync(join(here, "browser"))
		.filter((name) => /\.tsx?$/.test(name))
		.map((name) => ({ content: read(`browser/${name}`), extension: name.endsWith(".ts") ? "ts" : "tsx" })),
]));
await build({
	absWorkingDir: here,
	stdin: {
		contents: `@import "tailwindcss/preflight.css" layer(base);
@import "./styles/tone.css";
@import "./styles/tone-fonts.css";
@layer utilities { ${utilities} }`,
		loader: "css",
		resolveDir: here,
	},
	bundle: true,
	outfile: "dist/browser.css",
	assetNames: "fonts/[name]-[hash]",
	loader: { ".woff": "file", ".woff2": "file" },
});
