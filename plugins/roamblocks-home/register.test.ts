import assert from "node:assert/strict";
import { resolve } from "node:path";
import { test } from "node:test";
import { botNameKey } from "./contacts.ts";
import { readBook } from "./directory.ts";
import { registrationFor } from "./register.ts";

const form = {
	request: "create-01",
	name: "  Studio Bot  ",
	note: " 核对排期 ",
	face: "0",
	folder: "sample",
	projects: ["project"],
};
const contact = {
	id: "first",
	name: "Studio Bot",
	note: "核对排期",
	face: form.face,
	projects: [{ id: "project", folder: resolve(form.folder) }],
};
const created = { ...contact, createRequest: form.request };
function records(...bots: unknown[]) {
	return readBook({ owner: "owner", bots }, "owner").records;
}

test("新建 Bot 只按原请求和原资料恢复，创建编号不进入联系人资料", () => {
	const fresh = registrationFor(records(), form);
	assert.equal(fresh.existing, undefined);
	assert.equal(fresh.name, contact.name);
	assert.equal(fresh.note, contact.note);
	const saved = records(created);
	assert.equal(registrationFor(saved, form).existing?.profile.id, contact.id);
	assert.equal(Object.hasOwn(saved[0]!.profile, "createRequest"), false);
	for (const patch of [{ name: "另一个 Bot" }, { face: "1" }, { note: "其他职责" }, { request: "create-02" }]) {
		assert.throws(() => registrationFor(saved, { ...form, ...patch }));
	}
	assert.throws(() => readBook({ owner: "other", bots: [created] }, "owner"));
});

test("旧联系人、重名和重复编号都不能成为另一位 Bot 的重试目标", () => {
	const other = { ...contact, id: "second", name: "ＳＴＵＤＩＯ   bot" };
	assert.equal(botNameKey(other.name), botNameKey(form.name));
	assert.throws(() => registrationFor(records(contact), form));
	assert.throws(() => registrationFor(records(other), form));
	assert.throws(() => registrationFor(records(created, other), form));
	assert.throws(() => registrationFor(records(created, { ...created, id: "second", name: "另一个" }), form));
	assert.throws(() => registrationFor(records({ ...created, projects: [] }), form));
	assert.equal(registrationFor(records(contact), { ...form, name: "另一位" }).existing, undefined);
});

test("无效的创建请求在创建会话前被拒绝", () => {
	for (const name of [" ", "Ｂｕｎｎｙ", "a\nb", "\ud800", "a".repeat(41)]) {
		assert.throws(() => registrationFor([], { ...form, name }));
	}
	for (const patch of [{ request: "" }, { face: "5" }, { note: " " }, { note: "a".repeat(81) }]) {
		assert.throws(() => registrationFor([], { ...form, ...patch }));
	}
});
