import assert from "node:assert/strict";
import { it } from "node:test";
import { setTimeout as delay } from "node:timers/promises";
import {
	BACKGROUND_CONTEXT as background,
	idOf,
	ThingsList,
	uuidv7,
	Workspace,
	withTicks,
} from "@earendil-works/pi-roam/v1";
import { AgentConversation, AgentKind } from "@earendil-works/pi-roam/v1/sessions";
import { owner, person, TEST_MODEL_PROVIDER, testServer } from "@earendil-works/pi-roam/v1/testing";
import { call, connect, plugin, session } from "./testing.ts";

type Job = {
	id: string;
	nextAt: number;
	status: string;
	runs: number;
	timezone: string;
	history: { due: number; at: number; result: string }[];
};
type Inspection = { inputs: { author: string; text: string }[]; jobs: Job[] };
type Wake = { inputs: Inspection["inputs"]; denied: boolean[] };
const inputs = `
const {entries,truncated}=await tools.pi__context__tools__read({mode:"range",from:1,limit:50});
if(truncated) throw Error("记录不完整");
const inputs=entries.filter(e=>e.role==="user" && e.author?.startsWith("plugin "));
`;
const inspect = `${inputs}\nreturn {inputs,jobs:await tools.rb__bunny__cron_list({})};
`;
const reject = `
async function denied(run) {
  try { await run(); return false; } catch { return true; }
}
`;
const wake = `
${reject}
${inputs}
const id = inputs.at(-1).text.split(" ")[1];
return {inputs,denied:[
  await denied(()=>tools.rb__bunny__cron_create({expression:"0 0 * * *",text:"提醒自建计划"})),
  await denied(()=>tools.rb__bunny__cron_pause({id})),
  await denied(()=>tools.rb__bunny__cron_delete({id})),
  await denied(()=>tools.rb__bunny__cron_list({}))
]};
`;

it("周期计划重启恢复，去重、暂停、修改、恢复、取消和两轮唤醒", async () => {
	let server = await testServer({ plugins: [plugin, TEST_MODEL_PROVIDER], leaveOut: ["ssh"] }, background);
	try {
		const manager = await session(server, "周期测试", [
			call(`
const create=tools.rb__bunny__cron_create;
const args={intervalSeconds:5,text:"核对交付",maxRuns:2,requestId:"follow-up"};
let denied=false;
try { await create(args); } catch { denied=true; }
await tools.rb__bunny__enable({});
const initial=await create(args);
const again=await create(args);
let conflict=false;
try { await create({...args,text:"不同内容"}); } catch { conflict=true; }
const paused=await tools.rb__bunny__cron_pause({id:initial.id});
const other=await create({intervalSeconds:5,maxRuns:1,text:"取消样本"});
const cancelled=await tools.rb__bunny__cron_delete({id:other.id});
const repeat=await tools.rb__bunny__cron_delete({id:other.id});
const timed=await create({expression:"0 9 1 jan *",timezone:"Asia/Shanghai",text:"年度核对"});
return {denied,conflict,initial,again,paused,cancelled,repeat,timed};
`),
			"已暂停",
			call(`
const [job]=await tools.rb__bunny__cron_list({});
const resumed=await tools.rb__bunny__cron_resume({id:job.id});
const change={id:job.id,text:"复核交付",requestId:"change"};
const updated=await tools.rb__bunny__cron_update(change);
const again=await tools.rb__bunny__cron_update(change);
return {job,resumed,updated,again};
`),
			"已恢复",
			call(wake),
			"首轮",
			call(wake),
			"次轮",
			call(inspect),
			"复查",
		]);
		await manager.send("安排周期计划，暂停第一条并取消第二条");
		const first = await manager.wait<{
			denied: boolean;
			conflict: boolean;
			initial: Job;
			again: Job;
			paused: Job;
			cancelled: Job;
			repeat: Job;
			timed: Job;
		}>("已暂停");
		assert.ok(first.denied && first.conflict);
		assert.deepEqual(first.again, first.initial);
		assert.deepEqual(first.repeat, first.cancelled);
		assert.equal(first.cancelled.status, "cancelled");
		assert.equal(first.paused.status, "paused");
		assert.equal(first.paused.nextAt, null);
		assert.equal(first.initial.timezone, Intl.DateTimeFormat().resolvedOptions().timeZone);
		assert.equal(first.timed.timezone, "Asia/Shanghai");
		assert.equal(new Date(first.timed.nextAt).getUTCHours(), 1);
		await delay(Math.max(0, first.initial.nextAt - Date.now()) + 500);
		await manager.send("恢复第一条，修改跟进内容");
		const { job, resumed, updated, again } = await manager.wait<{ job: Job; resumed: Job; updated: Job; again: Job }>(
			"已恢复",
		);
		assert.deepEqual(job, first.paused);
		assert.equal(resumed.status, "scheduled");
		assert.deepEqual(again, updated);
		assert.ok(Date.now() < updated.nextAt);
		await server.stop(background);
		// Leave the server offline for multiple slots, then check that only one catch-up is admitted.
		await delay(Math.max(0, updated.nextAt + 10_500 - Date.now()));
		server = await server.restart(background);
		const restored = await connect(server, manager.id);
		const one = await restored.wait<Wake>("首轮");
		assert.deepEqual(one.denied, [true, true, true, true]);
		assert.equal(one.inputs.length, 1);
		const two = await restored.wait<Wake>("次轮");
		assert.deepEqual(two.denied, [true, true, true, true]);
		assert.equal(two.inputs.length, 2);
		for (const [i, input] of two.inputs.entries()) {
			assert.equal(input.author, "plugin 总管周期提醒");
			assert.ok(input.text.includes(`第 ${i + 1} 次跟进`));
			assert.match(input.text, /复核交付/);
		}
		server = await server.restart(background);
		const checked = await connect(server, manager.id);
		await checked.send("核对终止状态");
		const final = await checked.wait<Inspection>("复查");
		assert.deepEqual(final.inputs, two.inputs);
		assert.equal(final.jobs.length, 3);
		const completed = final.jobs[0]!;
		const next = completed.history[1]!.due;
		const at = completed.history[0]!.at;
		assert.ok(at >= updated.nextAt + 10_000);
		assert.ok(next > at && next <= at + 5000);
		assert.equal((next - updated.nextAt) % 5000, 0);
		assert.equal(completed.runs, 2);
		assert.equal(completed.status, "completed");
		assert.equal(completed.nextAt, null);
		assert.deepEqual(
			completed.history.map((h) => h.result),
			["queued", "queued"],
		);
		assert.deepEqual(
			completed.history.map((h) => h.due),
			[updated.nextAt, next],
		);
		assert.ok(completed.history.every((h) => h.at >= h.due));
		assert.deepEqual(final.jobs[1], first.cancelled);
	} finally {
		await server.close(background);
	}
});

it("停用期间到期的周期计划终止，重新启用后可查", async () => {
	const server = await testServer({ plugins: [plugin, TEST_MODEL_PROVIDER], leaveOut: ["ssh"] }, background);
	try {
		const manager = await session(server, "停用测试", [
			call(`
await tools.rb__bunny__enable({});
const job=await tools.rb__bunny__cron_create({intervalSeconds:5,maxRuns:1,text:"停用样本"});
await tools.rb__bunny__disable({});
return job;
`),
			"已停用",
			call(`await tools.rb__bunny__enable({});\n${inspect}`),
			"停用后核对",
		]);
		await manager.send("安排周期计划后停用");
		const pending = await manager.wait<Job>("已停用");
		await delay(Math.max(0, pending.nextAt - Date.now()) + 1000);
		await manager.send("重新启用并核对");
		const result = await manager.wait<Inspection>("停用后核对");
		assert.deepEqual(result.inputs, []);
		assert.equal(result.jobs[0]?.status, "blocked");
		assert.equal(result.jobs[0]?.runs, 0);
		assert.equal(result.jobs[0]?.history[0]?.result, "blocked");
	} finally {
		await server.close(background);
	}
});

it("短间隔必须限制总次数，修改计划也受限制", async () => {
	const server = await testServer({ plugins: [plugin, TEST_MODEL_PROVIDER], leaveOut: ["ssh"] }, background);
	try {
		const manager = await session(server, "次数限制", [
			call(`
${reject}
await tools.rb__bunny__enable({});
const create=tools.rb__bunny__cron_create;
const args={intervalSeconds:5,text:"高频样本"};
const missing=await denied(()=>create(args));
const excessive=await denied(()=>create({...args,maxRuns:11}));
const regular=await create({intervalSeconds:60,text:"一分钟"});
const fast=await denied(()=>tools.rb__bunny__cron_update({id:regular.id,intervalSeconds:59}));
const bounded=await create({...args,maxRuns:10});
const invalid=await denied(()=>tools.rb__bunny__cron_update({id:bounded.id,maxRuns:11}));
await tools.rb__bunny__cron_delete({id:bounded.id});
await tools.rb__bunny__cron_delete({id:regular.id});
return {missing,excessive,fast,invalid,jobs:await tools.rb__bunny__cron_list({})};
`),
			"次数核对",
		]);
		await manager.send("测试短间隔限制并取消样本");
		const result = await manager.wait<{
			missing: boolean;
			excessive: boolean;
			fast: boolean;
			invalid: boolean;
			jobs: Job[];
		}>("次数核对");
		assert.ok(result.missing && result.excessive && result.fast && result.invalid);
		assert.deepEqual(
			result.jobs.map((job) => job.status),
			["cancelled", "cancelled"],
		);
	} finally {
		await server.close(background);
	}
});

it("共享会话和获准访问的非站长均无法读写周期计划", async () => {
	const server = await testServer({ plugins: [plugin, TEST_MODEL_PROVIDER], leaveOut: ["ssh"] }, background);
	try {
		const check = [
			call(`
${reject}
await tools.rb__bunny__enable({});
return [
  await denied(()=>tools.rb__bunny__cron_create({expression:"0 9 * * *",text:"拒绝样本"})),
  await denied(()=>tools.rb__bunny__cron_list({}))
];
`),
			"拒绝核对",
		];
		const shared = await session(server, "共享测试", check, true);
		await shared.send("共享会话尝试创建和查询");
		assert.deepEqual(await shared.wait("拒绝核对"), [true, true]);

		const manager = await session(server, "访客测试", check);
		const visitor = await person(server, { name: "访客", in: [manager.id] }, background);
		const client = await server.client(visitor, background);
		await client.root(async (ctx) => {
			const workspace = manager.id;
			const agents = await ctx.get(ThingsList, { workspace, kind: AgentKind.name, from: "" });
			const rows = (await agents.list.watch(ctx)).value.rows;
			const agent = await ctx.get(AgentKind.contract, { workspace, thing: idOf(AgentKind, rows[0]!)! });
			const conversation = (await agent.main.watch(ctx)).value;
			assert.ok(conversation);
			const feed = await ctx.get(AgentConversation, { session: manager.id, conversation });
			await withTicks(feed, "send")!.submit(
				{ parts: ["访客尝试创建和查询"], whenBusy: "steer", requestId: uuidv7() },
				ctx,
			);
		}, background);
		assert.deepEqual(await manager.wait("拒绝核对"), [true, true]);
	} finally {
		await server.close(background);
	}
});

it("到期前转为共享，停止投递并禁止查阅，恢复独享后可查", async () => {
	const server = await testServer({ plugins: [plugin, TEST_MODEL_PROVIDER], leaveOut: ["ssh"] }, background);
	try {
		const manager = await session(server, "权限变更", [
			call(`
await tools.rb__bunny__enable({});
return await tools.rb__bunny__cron_create({intervalSeconds:10,maxRuns:1,text:"共享前样本"});
`),
			"已安排",
			call(`${reject}\nreturn await denied(()=>tools.rb__bunny__cron_list({}));`),
			"共享核对",
			call(inspect),
			"恢复核对",
		]);
		const client = await server.client(await owner(server, background), background);
		const share = (shared: boolean) =>
			client.root(async (ctx) => {
				const workspace = await ctx.get(Workspace, { workspace: manager.id });
				await withTicks(workspace, "share")!.setPrivate({ private: !shared }, ctx);
			}, background);
		await manager.send("安排单次周期样本");
		const pending = await manager.wait<Job>("已安排");
		await share(true);
		assert.ok(Date.now() < pending.nextAt);
		await delay(Math.max(0, pending.nextAt - Date.now()) + 1500);
		await manager.send("共享状态下查询");
		assert.equal(await manager.wait("共享核对"), true);
		await share(false);
		await manager.send("恢复独享后核对");
		const result = await manager.wait<Inspection>("恢复核对");
		assert.deepEqual(result.inputs, []);
		assert.equal(result.jobs[0]?.status, "blocked");
		assert.equal(result.jobs[0]?.runs, 0);
	} finally {
		await server.close(background);
	}
});
