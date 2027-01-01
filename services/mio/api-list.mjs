import { withMioBadge } from "../../coordinator/attribution.ts";

const tools = {
	"workspace.roots": "列出项目授权根",
	"workspace.files.list": "列目录及版本",
	"workspace.files.read": "读取文本及版本",
	"workspace.files.download": "按偏移取二进制块",
	"workspace.files.write": "按版本写入文本",
	"workspace.files.upload": "分块续传并提交",
	"workspace.files.mkdir": "创建目录",
	"workspace.files.rename": "按版本重命名",
	"workspace.files.remove": "按版本删除",
	"workspace.files.diff": "比较本机文件和候选文本",
	"workspace.terminal.open": "创建受限终端",
	"workspace.terminal.list": "列出终端状态",
	"workspace.terminal.input": "写入终端",
	"workspace.terminal.resize": "调整行列",
	"workspace.terminal.stop": "终止终端",
	"workspace.browser.open": "打开隔离标签",
	"workspace.browser.list": "列出标签",
	"workspace.browser.navigate": "导航或刷新",
	"workspace.browser.input": "提交鼠标、键盘或输入法事件",
	"workspace.browser.resize": "调整视口",
	"workspace.browser.close": "关闭标签",
	"workspace.terminal.output": "订阅终端输出及回放",
	"workspace.browser.frames": "订阅 JPEG 帧",
};

import evidence from "./api-evidence.json" with { type: "json" };

const scopes = { project: "项目", global: "全局", optional: "私人或项目" };
export function apiList(api) {
	const lines = [
		"# Mio API v1",
		"",
		"[机器契约](api.v1.json)给出每个方法的入参、结果、响应包装与错误。[接线说明](README.md)包含启动配置、示例和重连流程。",
		"",
		"以下状态按隔离测试记录。联测表示已从真实 HTTP 或 WebSocket 入口调用。[实测记录](api-evidence.json)按接口列出成功调用的测试名称。未测表示没有成功调用记录。逐方法测试使用受控运行时和独立临时目录。原生 Pi 另见[联测记录](acceptance/README.md)。",
		"",
		"## 入口",
		"",
		"| 方法 | 用途 | 状态 |",
		"| --- | --- | --- |",
		"| GET /v1/contract | 读取当前加载的接口 | 联测 |",
		"| POST /v1/rpc | 统一读写入口 | 联测 |",
		"| WS /v1/events | 补读和推送业务事件 | 联测 |",
		"| WS /v1/stream | 订阅单个工作现场资源 | 联测 |",
		"",
		"## RPC 和工作现场订阅",
		"",
		"| 方法 | 用途 | 范围 | 操作 | 权限 | 验证 |",
		"| --- | --- | --- | --- | --- | --- |",
	];
	const entries = Object.entries({ ...api.methods, ...api.websocket.streams.methods }).sort(
		([left], [right]) => left.localeCompare(right, "en"),
	);
	for (const [name, spec] of entries) {
		const desc = spec.description ?? tools[name];
		if (!desc) throw Error(`缺少接口说明 ${name}`);
		const state = Object.hasOwn(evidence, name) && evidence[name].length ? "联测" : "未测";
		const op = spec.event ? "订阅" : spec.write ? "写" : "读";
		lines.push(
			`| \`${name}\` | ${desc} | ${scopes[spec.scope] ?? "项目"} | ${op} | ${spec.capability ?? "站长"} | ${state} |`,
		);
	}
	lines.push(
		"",
		"## 桌面任务文件授权",
		"",
		"桌面逐文件写入交办提交 `paths` 和 `expectedGrantVersion`。`paths` 是本次选中的 1–32 个现有受控文本文件，使用 `/` 分隔的相对路径。授权版本取自选择文件时的项目记录。版本不符时拒绝建单，重新选择后才可提交。只读交办不传这两个字段。",
		"",
		"逐文件写入任务绑定原物理目录。恢复、返工、复审和重开都要核对原绑定。目录被换绑、替换或原绑定无法核实，须重新交办并选择文件。旧任务与进度仍可查。既有固定运行时不改变授权规则。",
		"",
		"## 聊天记录分页",
		"",
		"`message.list` 默认从最早记录开始，按加入顺序返回。传入 `newest: true` 则从最新开始倒序返回。下一页沿用相同方向，将 `next` 作为 `after`。`next` 为 `null` 时停止。",
		"",
		"只在倒序首屏传入 `anchorId`，可从当前会话中一条可见消息开始向前读。该页包含目标消息。目标不可见时返回 `NOT_FOUND`。",
		"",
		"## 附件与投递状态",
		"",
		"先查 `service.status` 的 `attachments`。普通存储限制见 `storage`，原生提及限制见 `runtime`。没有相应声明时返回 `null`。单件上限取 `maxBytesPerItem` 和 `maxBytesTotal` 除以附件数后向下取整的较小值。",
		"",
		"发送前拒绝保留原草稿。已排队的消息若确认未提交，返回 `failed` 和 `failureCode`。投递结果未知时返回 `uncertain`，用 `message.recover` 查询原请求。",
		"",
		"## 业务事件",
		"",
		"每条事件含 `seq`、`projectId`、`type`、`at` 和 `data`。时间为 Unix 毫秒。以下记录类事件的 `data` 包含 `id` 和 `revision`。收到后按标识重读最新记录。",
		"",
		"| 记录 | 新建 | 更新 |",
		"| --- | --- | --- |",
	);
	for (const event of api.websocket.events.event.properties.type.enum.filter((name) =>
		name.endsWith(".created"),
	)) {
		const kind = event.split(".")[0];
		lines.push(`| ${kind} | \`${event}\` | \`${kind}.changed\` |`);
	}
	lines.push(
		"",
		"其他事件的载荷字段如下。",
		"",
		"| 事件 | data |",
		"| --- | --- |",
		"| `memory.forgotten` | 已删除的记忆编号 `id` |",
		"| `job.progress` | 请求编号 `id`，调用 `job.progress` 读当前片段 |",
		"| `usage.changed` | 请求编号 `id`，刷新用量 |",
		"| `workspace.changed` | 资源编号 `id`、类型 `kind`、动作 `action` |",
		"",
		"## 工作现场流",
		"",
		"终端订阅首帧包含 `id` 和 `after`。服务返回 `output`、`gap` 或 `exit`。每帧含 `id` 和 `seq`，输出附 `data`，退出附 `code`。收到缺口后重置终端视图。",
		"",
		"浏览器订阅首帧包含标签 `id`。服务返回 `frame` 或 `closed`。画面含 `id`、`seq`、`url`、`width`、`height`、`format` 和 `data`。每帧均为完整 JPEG。断开后重新订阅原标签。",
		"",
		"## 错误",
		"",
		"| 错误码 | HTTP | 处理方式 |",
		"| --- | --- | --- |",
	);
	const messages = {
		INVALID_ARGUMENT: "检查字段及类型",
		UNAUTHENTICATED: "重新核对本机身份",
		FORBIDDEN: "核对项目、目标和能力",
		NOT_FOUND: "重新查找资源",
		CONFLICT: "重读状态和版本，核实原操作",
		LIMIT: "缩小请求或分块",
		CANCELLED: "停止请求并检查授权",
		UNAVAILABLE: "检查服务配置或等待恢复",
		INTERNAL: "先核对原请求结果再决定是否重试",
	};
	for (const [code, status] of Object.entries(api.errors))
		lines.push(`| \`${code}\` | ${status} | ${messages[code]} |`);
	return withMioBadge(`${lines.join("\n")}\n`);
}
