import assert from "node:assert/strict";
import { it } from "node:test";
import { setTimeout as delay } from "node:timers/promises";
import { BACKGROUND_CONTEXT as background } from "@earendil-works/pi-roam/v1";
import { TEST_MODEL_PROVIDER, testServer } from "@earendil-works/pi-roam/v1/testing";
import { call, connect, plugin, session } from "./testing.ts";

type Reminder = { id: string; at: number; text: string; status: string };
const create = `
const create=tools.rb__bunny__reminder_create;
const cancel=tools.rb__bunny__reminder_cancel;
const at=Date.now()+3500;
const args={at,text:"核对交付",requestId:"follow-up"};
let denied=false;
try { await create(args); } catch { denied=true; }
await tools.rb__bunny__enable({});
const pending=await create(args);
const again=await create(args);
let conflict=false;
try { await create({...args,text:"不同内容"}); } catch { conflict=true; }
const other=await create({at:at-500,text:"取消样本"});
const cancelled=await cancel({id:other.id});
const repeat=await cancel({id:other.id});
return {denied,conflict,pending,again,cancelled,repeat};
`;
const inspect = `
const {entries,truncated}=await tools.pi__context__tools__read({mode:"range",from:1,limit:50});
if(truncated) throw Error("记录不完整");
const inputs=entries.filter(e=>e.role==="user" && e.author?.startsWith("plugin "));
return {inputs,rows:await tools.rb__bunny__reminder_list({})};
`;

it("重启恢复一次性提醒，取消和重复请求不产生额外输入", async () => {
	let server = await testServer({ plugins: [plugin, TEST_MODEL_PROVIDER], leaveOut: ["ssh"] }, background);
	try {
		const manager = await session(server, "提醒测试", [
			call(create),
			"已安排",
			call(inspect),
			"已收到",
			call(inspect),
			"再次核对",
		]);
		await manager.send("安排提醒并取消第二条");
		const { denied, conflict, pending, again, cancelled, repeat } = await manager.wait<{
			denied: boolean;
			conflict: boolean;
			pending: Reminder;
			again: Reminder;
			cancelled: Reminder;
			repeat: Reminder;
		}>("已安排");
		assert.ok(denied);
		assert.ok(conflict);
		assert.equal(pending.status, "scheduled");
		assert.deepEqual(again, pending);
		assert.equal(cancelled.status, "cancelled");
		assert.deepEqual(repeat, cancelled);
		assert.ok(Date.now() < pending.at);
		server = await server.restart(background);
		// Wait for the start pass to deliver the reminder without a person's message.
		const restored = await connect(server, manager.id);
		const received = await restored.wait<{ inputs: { author: string; text: string }[]; rows: Reminder[] }>("已收到");
		assert.ok(Date.now() >= pending.at);
		assert.deepEqual(received.rows, [{ ...pending, status: "queued" }, cancelled]);
		assert.equal(received.inputs.length, 1);
		assert.equal(received.inputs[0]?.author, "plugin 总管提醒");
		assert.match(received.inputs[0]!.text, /核对交付/);
		server = await server.restart(background);
		const checked = await connect(server, manager.id);
		await checked.send("复查提醒");
		assert.deepEqual(await checked.wait("再次核对"), received);

		const disabled = await session(server, "停用测试", [
			call(`
await tools.rb__bunny__enable({});
const row=await tools.rb__bunny__reminder_create({at:Date.now()+1500,text:"停用样本"});
await tools.rb__bunny__disable({});
return row;
`),
			"已停用",
			call(`await tools.rb__bunny__enable({});\n${inspect}`),
			"停用后核对",
		]);
		await disabled.send("安排提醒后停用");
		const scheduled = await disabled.wait<Reminder>("已停用");
		await delay(Math.max(0, scheduled.at - Date.now()) + 1000);
		await disabled.send("重新启用并核对");
		assert.deepEqual(await disabled.wait("停用后核对"), {
			inputs: [],
			rows: [{ ...scheduled, status: "blocked" }],
		});
	} finally {
		await server.close(background);
	}
});
