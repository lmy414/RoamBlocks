// #173 跨模块契约。原生身份由适配器核验，Mio 只传已授权的委托。
export type Model = { provider: string; model: string; thinking?: string };
export type Offer = { provider: string; model: string; thinking: string[]; estimateMicros?: number };
export type Job = {
	id: string;
	kind: "chat" | "execute" | "review" | "watch" | "dispatch" | "plan";
	projectId: string | null;
	botId: string | null;
	sessionId: string;
	role: "private" | "main" | "listener" | "planner" | "reviewer" | "executor";
	nativeSessionId: string | null;
	taskId: string | null;
	round: number;
	requestId: string;
	text: string;
	attachments: { id: string; name: string; mime: string; data: string }[];
	model: Model | null;
	grant: { roots: string[]; permissions: string[]; write: boolean; paths?: string[] };
	evidence?: string;
	// 每轮独立审查使用新身份，长期角色只用于查阅。执行者与审查者均需核实原分支、工作树及待审提交。
	reviewerSessionId?: string;
	tree?: string;
	branch?: string;
	head?: string;
	previous?: string;
	history: { role: string; text: string }[];
	// 只读进度仅随普通聊天提供，禁止据此改变任务状态。
	progress?: {
		taskId: string;
		projectId: string;
		round: number;
		state: string;
		paused: boolean;
		reason: string | null;
		verdict: string | null;
		stepId: string;
		updatedAt: number;
	}[];
	memories: { id: string; text: string }[];
};
export type RuntimeEvent =
	| { type: "bound"; nativeSessionId: string; branch?: string; tree?: string }
	| { type: "delta" | "progress"; text: string }
	| {
			type: "usage";
			id: string;
			provider: string;
			model: string;
			thinking?: string;
			input: number;
			output: number;
			durationMs: number;
			costMicros?: number;
			basis: "provider" | "catalog" | "unknown";
	  };
export type Context = { signal: AbortSignal; emit: (event: RuntimeEvent) => void };
export type Reply = { head?: string; text: string; evidence?: string; verdict?: "pass" | "revise" | "hold" };
export interface Runtime {
	validateAttachments?(items: Job["attachments"]): void;
	attachmentLimits?: {
		mimeTypes: string[];
		maxItems: number;
		maxBytesPerItem: number;
		maxBytesTotal: number;
		maxLinesPerItem: number;
		maxNameLength: number;
	};
	// 仅确认没有提交才抛出 beforeSubmit:true。恢复和提交后的错误须保留原请求。
	status(): { available: boolean; reason?: string };
	models(): Offer[];
	// 每次提交、恢复均先校验原生绑定，发出 bound，再发送内容。写任务必须回传完整提交摘要。
	run(job: Job, context: Context): Promise<Reply>;
	// 仅查原请求。交付未知时返回 null，禁止再次提交。恢复不提供正文、历史、记忆、附件或写权限。
	recover(job: Job, context: Context): Promise<Reply | null>;
	stop(job: Job, context: Context): Promise<void>;
	close(): Promise<void>;
}
