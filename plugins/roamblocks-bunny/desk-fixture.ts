import assert from "node:assert/strict";
import { BACKGROUND_CONTEXT as ctx } from "@earendil-works/pi-roam/v1";
import { owner, type TestServer } from "@earendil-works/pi-roam/v1/testing";
import { type Dashboard, Manager } from "./contract.ts";
import { call, session } from "./testing.ts";

export const request = "请批准核对第二份样本";
export const taskTitle = "样本核对";
export const spaceName = "验收事项";
export const botName = "验收项目 BOT";

// Both endpoints are fresh sessions on the same throwaway test server. The peer
// reads the real delegation and returns its own task number and round.
export async function deskFixture(server: TestServer) {
	const bot = await session(
		server,
		botName,
		[
			call(`
		const {entries}=await tools.pi__context__tools__read({mode:"range",from:1,limit:50});
		const letter=entries.find(e=>e.role==="user" && e.author?.startsWith("session "));
		const match=letter.text.match(/RB-BUNNY\\/1 ([a-f0-9-]+) (\\d+) reported/);
		if (!match || !letter.text.includes("目标：${taskTitle}")) throw Error("委托不匹配");
		const message="RB-BUNNY/1 "+match[1]+" "+match[2]+" waiting_approval\\n${request}";
		return await tools.pi__agent_to_agent__messages__send({session:letter.text.split(" ")[1].split("，")[0],message});`),
			"已提交审批",
		],
		true,
	);
	const manager = await session(server, "验收总管", [
		call(`
		await tools.rb__bunny__enable({});
		return await tools.rb__bunny__space_create({name:"${spaceName}"});`),
		"已建立事项",
		call(`
		const [space]=await tools.rb__bunny__space_list({});
		return await tools.rb__bunny__assignment_create({space:space.id,title:"${taskTitle}",target:"${bot.id}",content:"核对样本",userWords:"核对样本",doneWhen:["核对凭证"]});`),
		"已派单",
		call(`return await tools.rb__bunny__assignment_list({});`),
		"已查单",
	]);
	const client = await server.client(await owner(server, ctx), ctx);
	const read = () =>
		client.root(async (root) => (await root.get(Manager, { session: manager.id })).read({}, root), ctx);
	async function waitFor(check: (data: Dashboard) => boolean, label: string) {
		const end = Date.now() + 12000;
		while (Date.now() < end) {
			const data = await read();
			if (check(data)) return data;
			await new Promise((resolve) => setTimeout(resolve, 100));
		}
		assert.fail(`等待 worker 状态超时 ${label}`);
	}
	async function delegate() {
		await manager.send("派给已关联的项目 BOT");
		const task = await manager.wait<Dashboard["tasks"][number]>("已派单");
		assert.equal(task.status, "running");
		assert.equal(task.target, bot.id);
		await bot.wait("已提交审批");
		await manager.send("查看回报");
		const [waiting] = await manager.wait<Dashboard["tasks"]>("已查单");
		assert.equal(waiting?.id, task.id);
		assert.equal(waiting.status, "waiting_approval");
		assert.equal(waiting.report, request);
		return task.id;
	}
	return { manager, bot, read, waitFor, delegate };
}
