// Node 26. No live Pi, account, project names or browser storage.
import { strict as assert } from "node:assert";
import { resolve } from "node:path";
import { test } from "node:test";
import { contacts, portraitSeed } from "../plugins/roamblocks-home/contacts.ts";
import { readBook } from "../plugins/roamblocks-home/directory.ts";

const a = { row: "a", name: "同名" };
const b = { row: "b", name: "同名" };
const c = { row: "c", name: "另一个标题" };
const projects = [{ row: "p" }, { row: "q" }, { row: "other" }];
const folders = [
	{ project: "p", label: "工作台" },
	{ project: "q", label: "组件" },
];
const directory = { bots: [{ id: "a", sessions: ["c"], folders }] };

test("Two differently named chats form a single contact, an unrelated matching name stays separate", () => {
	const rows = contacts(directory, [c, b, a], projects);
	assert.deepEqual(
		rows.map((r) => [r.id, r.name, r.direct, r.folders]),
		[
			["a", "同名", "a", folders],
			["b", "同名", "b", []],
		],
	);
	assert.deepEqual(contacts(directory, [a, b, c], projects), rows);
});

test("One available chat can serve two approved projects, with no dependence on the open chat", () => {
	const [primary] = contacts(directory, [a], projects);
	const [restored] = contacts(directory, [c], projects);
	assert.deepEqual(restored.folders, folders);
	assert.equal(restored.direct, "c");
	assert.equal(portraitSeed(restored.id), portraitSeed(primary.id));
	assert.notEqual(portraitSeed(restored.id), portraitSeed("b"));
	assert.deepEqual(contacts(directory, [], projects), []);
});

test("Live project selection and owner grants intersect, unassociated marks never inherit a folder", () => {
	assert.deepEqual(
		contacts(directory, [c], projects.slice(1))[0].folders,
		folders.slice(1),
	);
	assert.deepEqual(contacts(directory, [c], [])[0].folders, []);
	assert.deepEqual(contacts({ bots: [] }, [b], projects)[0].folders, []);
});

test("A mismatched owner, shared alias or conflicting project grant cannot grant a directory", () => {
	const entry = { id: "a", sessions: ["c"] };
	assert.throws(() => readBook({ owner: "other", bots: [entry] }, "self"));
	assert.throws(() =>
		readBook({ owner: "self", bots: [entry, { id: "c" }] }, "self"),
	);
	const grants = ["one", "two"].map((f) => ({ id: "p", folder: resolve(f) }));
	assert.throws(() =>
		readBook({ owner: "self", bots: [{ ...entry, projects: grants }] }, "self"),
	);
});

test("Only bounded embedded raster portraits are used. Relative and network folders stay out", () => {
	const local = "data:image/png;base64,iVBORw0KGgo=";
	const { records, bunnyAvatar } = readBook(
		{
			owner: "self",
			bunnyAvatar: local,
			bots: [
				{
					id: "a",
					avatar: local,
					projects: [
						{ id: "p", folder: "../other" },
						{ id: "q", folder: "//other/share" },
					],
				},
				{ id: "b", avatar: "https://example.invalid/photo.png" },
				{ id: "c", avatar: "data:image/svg+xml;base64,PHN2Zz4=" },
				{ id: "d", avatar: local + "a".repeat(140000) },
			],
		},
		"self",
	);
	assert.equal(bunnyAvatar, local);
	assert.equal(records[0].projects.size, 0);
	assert.deepEqual(
		records.map((entry) => entry.profile.avatar),
		[local, undefined, undefined, undefined],
	);
});
