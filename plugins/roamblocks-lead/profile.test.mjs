import assert from "node:assert/strict";
import test from "node:test";
import { sections } from "./profile.ts";

test("四段档案按约定顺序提供非空模板", () => {
	assert.deepEqual(
		sections.map(({ name }) => name),
		["总管·人格", "总管·偏好", "总管·记忆", "总管·项目"],
	);
	for (const { text } of sections) {
		assert.ok(text.trim());
	}
});

test("默认尊重用户意愿，不从闲聊自动派单或记事", () => {
	const [persona, preferences, memory] = sections;
	assert.match(persona.text, /闲聊.*不派单/);
	assert.match(preferences.text, /用户当前的要求优先/);
	assert.match(memory.text, /只有用户明确要求记住时，才/);
	assert.match(memory.text, /不记密钥或敏感隐私/);
});

test("项目联系表留空，委托前检查目标，回信后核验", () => {
	const { text } = sections[3];
	assert.match(text, /项目名：\s*项目 ID：\s*会话 ID：$/);
	assert.match(text, /先检查能否联系.*agent-to-agent.*默认排队/s);
	assert.match(text, /不转发私人聊天或档案/);
	assert.match(text, /主动回信.*核验结果/);
});
