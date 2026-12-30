import { Button } from "@earendil-works/elanor-react";
import type { SessionId } from "@earendil-works/pi-roam/v1";
import { useEffect, useRef, useState } from "react";
import styles from "./board.module.css";
import type { Assignment, Command, Dashboard, TaskEvent, TaskTree } from "./contract.ts";

type Props = {
	session: SessionId;
	data: Dashboard;
	layout: "A" | "B" | "C";
	busy: boolean;
	run: (command: Command) => Promise<void>;
};

const statuses = {
	queued: "排队中",
	dispatching: "派发中",
	running: "执行中",
	uncertain: "送达待核实",
	waiting_approval: "待审批",
	waiting_answer: "待答复",
	approved: "已批准，待续派",
	denied: "已拒绝",
	reported: "待验收",
	rejected: "验收退回",
	completed: "已验收",
	failed: "失败",
	stopped: "已停止",
	cancelled: "已取消",
} satisfies Record<Assignment["status"], string>;

const roles = { worker: "执行者", verifier: "核验者", explore: "探索者", mavis: "Mavis" };
const trees = { creating: "创建中", ready: "可用", releasing: "释放中", released: "已释放" };

function statusName(status: string) {
	return Object.hasOwn(statuses, status) ? statuses[status as Assignment["status"]] : status;
}

function assignee(task: Assignment) {
	return task.target ? `项目 BOT · ${task.target}` : `${roles[task.role]} · ${task.workerName}`;
}

function time(timestamp: number) {
	return new Date(timestamp).toLocaleString("zh-CN", {
		hour12: false,
		fractionalSecondDigits: 3,
		year: "numeric",
		month: "2-digit",
		day: "2-digit",
		hour: "2-digit",
		minute: "2-digit",
		second: "2-digit",
	});
}

function spaceName(data: Dashboard, id: string) {
	return data.spaces.find((space) => space.id === id)?.name ?? id;
}

function history(data: Dashboard, task: Assignment) {
	return data.events[task.id] ?? [];
}

function matches(data: Dashboard, task: Assignment, query: string) {
	if (!query) return true;
	const fields = [
		spaceName(data, task.space),
		assignee(task),
		statuses[task.status],
		task,
		history(data, task),
		data.trees.find((tree) => tree.id === task.id),
	];
	return fields.some((field) => JSON.stringify(field)?.toLowerCase().includes(query));
}

export function Board(props: Props) {
	const { data } = props;
	const [space, setSpace] = useState("");
	const [status, setStatus] = useState("");
	const [search, setSearch] = useState("");
	const query = search.trim().toLowerCase();
	const tasks = data.tasks.filter(
		(task) => (!space || task.space === space) && (!status || task.status === status) && matches(data, task, query),
	);
	const spaceIds = new Set([...data.spaces.map((item) => item.id), ...data.tasks.map((task) => task.space)]);
	return (
		<div className={styles.stack}>
			<div className={styles.filters}>
				<label>
					事项
					<select value={space} onChange={(event) => setSpace(event.target.value)}>
						<option value="">全部事项</option>
						{Array.from(spaceIds, (id) => (
							<option key={id} value={id}>
								{spaceName(data, id)}
							</option>
						))}
					</select>
				</label>
				<label>
					状态
					<select value={status} onChange={(event) => setStatus(event.target.value)}>
						<option value="">全部状态</option>
						{Object.entries(statuses).map(([id, label]) => (
							<option key={id} value={id}>
								{label}
							</option>
						))}
					</select>
				</label>
				<label>
					查找任务
					<input
						type="search"
						value={search}
						onChange={(event) => setSearch(event.target.value)}
						placeholder="标题、受托人、回报或事件"
					/>
				</label>
			</div>
			<div className={styles.row}>
				<output>
					显示 {tasks.length} / {data.tasks.length} 项任务
				</output>
				{(space || status || search) && (
					<Button
						density="compact"
						onClick={() => {
							setSpace("");
							setStatus("");
							setSearch("");
						}}
					>
						清除筛选
					</Button>
				)}
			</div>
			{tasks.length ? (
				<TaskList {...props} tasks={tasks} />
			) : (
				<p>{data.tasks.length ? "没有匹配的任务。请调整筛选条件。" : "当前会话还没有委托任务。"}</p>
			)}
		</div>
	);
}

export function Approvals(props: Props) {
	const { data } = props;
	const [feedback, setFeedback] = useState("");
	const pending = data.tasks.filter((task) => task.status === "waiting_approval");
	const decisions = data.tasks
		.flatMap((task) =>
			history(data, task)
				.filter((event) => event.status === "approved" || event.status === "denied")
				.map((event) => ({ task, event })),
		)
		.sort((a, b) => b.event.seq - a.event.seq);
	return (
		<div className={styles.stack}>
			<p>这里仅处理委托放行。Pi 的工具权限仍由 Pi 单独确认。</p>
			<p>批准后，需由总管主动续派。拒绝后，该委托不能续派。</p>
			{feedback && <output>{feedback}</output>}
			<strong>待审批 · {pending.length}</strong>
			{pending.length ? (
				<TaskList {...props} tasks={pending} onDecision={setFeedback} />
			) : (
				<p>当前没有等待站长决定的委托。</p>
			)}
			{decisions.length > 0 && (
				<details>
					<summary>审批记录 · {decisions.length}</summary>
					{decisions.map(({ task, event }) => (
						<section key={event.seq} className={styles.entry}>
							<strong>
								{task.title} · {spaceName(data, task.space)}
							</strong>
							<div className={styles.note}>{task.id}</div>
							<EventLine event={event} />
						</section>
					))}
				</details>
			)}
		</div>
	);
}

type ListProps = Props & { tasks: Assignment[]; onDecision?: (message: string) => void };

function TaskList(props: ListProps) {
	const { data, layout, tasks } = props;
	const [selected, select] = useState("");
	const current = tasks.find((task) => task.id === selected) ?? tasks[0];
	if (layout === "C") {
		return (
			<div className={styles.split}>
				<div className={styles.stack}>
					{tasks.map((task) => (
						<button
							type="button"
							className={styles.pick}
							key={task.id}
							aria-pressed={task === current}
							onClick={() => select(task.id)}
						>
							<TaskSummary data={data} task={task} />
						</button>
					))}
				</div>
				<TaskDetails key={current.id} {...props} task={current} />
			</div>
		);
	}
	if (layout === "B") {
		return (
			<div className={styles.compact}>
				{tasks.map((task) => (
					<details key={task.id}>
						<summary>
							<TaskSummary data={data} task={task} />
						</summary>
						<TaskDetails {...props} task={task} />
					</details>
				))}
			</div>
		);
	}
	return (
		<div className={styles.stack}>
			{Array.from(
				Map.groupBy(tasks, (task) => task.space),
				([space, group]) => (
					<section key={space} className={styles.stack}>
						<strong>
							{spaceName(data, space)} · {group.length} 项
						</strong>
						{group.map((task) => (
							<details key={task.id} open={!!props.onDecision}>
								<summary>
									<TaskSummary data={data} task={task} />
								</summary>
								<TaskDetails {...props} task={task} />
							</details>
						))}
					</section>
				),
			)}
		</div>
	);
}

function TaskSummary({ data, task }: { data: Dashboard; task: Assignment }) {
	return (
		<>
			<strong>{task.title}</strong>{" "}
			<span className={styles.note}>
				{statuses[task.status]} · 第 {task.round} 轮 · {spaceName(data, task.space)}
			</span>
			<span className={styles.source}>{assignee(task)}</span>
		</>
	);
}

function TaskDetails({ data, task, busy, run, onDecision }: ListProps & { task: Assignment }) {
	const events = history(data, task);
	const tree = data.trees.find((item) => item.id === task.id);
	const space = data.spaces.find((item) => item.id === task.space);
	return (
		<article className={styles.entry}>
			<strong>
				{task.title} · 第 {task.round} 轮
			</strong>
			<div className={styles.note}>
				{task.id} · {time(task.updatedAt)}
			</div>
			<div>受托人　{assignee(task)}</div>
			{task.conversation && <div>执行对话　{task.conversation}</div>}
			{task.reviewOf && (
				<div>
					核验任务　{task.reviewOf} · 第 {task.reviewRound} 轮
				</div>
			)}
			{task.report && <Field label={onDecision ? "审批请求" : "本轮回报"} value={task.report} />}
			{space?.context && <Field label="事项背景" value={space.context} />}
			<Field label="站长原话" value={task.userWords} />
			<Field label="本轮委托" value={task.content} />
			<Field label="验收标准" value={task.doneWhen.join("\n")} />
			{tree ? <TreeDetails tree={tree} /> : task.worktree && <p>已申请工作树 · {task.repo}</p>}
			{onDecision && <Decision key={task.round} task={task} busy={busy} run={run} onDecision={onDecision} />}
			<details>
				<summary>事件时间线 · {events.length} 条</summary>
				{events.length ? (
					<ol className={styles.timeline}>
						{events
							.slice()
							.sort((a, b) => a.seq - b.seq)
							.map((event) => (
								<li key={event.seq}>
									<EventLine event={event} />
								</li>
							))}
					</ol>
				) : (
					<p>暂无事件记录。</p>
				)}
			</details>
		</article>
	);
}

function Field({ label, value }: { label: string; value: string }) {
	return (
		<div className={styles.field}>
			<strong>{label}</strong>
			<div>{value}</div>
		</div>
	);
}

function TreeDetails({ tree }: { tree: TaskTree }) {
	return (
		<details>
			<summary>
				工作树 · {trees[tree.status]} · {tree.branch}
			</summary>
			<div>仓库　{tree.repo}</div>
			<div>目录　{tree.folder}</div>
			<div>基线　{tree.base}</div>
			{tree.head && <div>当前提交　{tree.head}</div>}
			{tree.ahead !== undefined && <div>领先 {tree.ahead} 个提交</div>}
			{tree.dirty !== undefined && <div>{tree.dirty ? "有未提交改动" : "工作树干净"}</div>}
			{tree.changes?.map((change) => (
				<div key={change}>{change}</div>
			))}
		</details>
	);
}

function EventLine({ event }: { event: TaskEvent }) {
	const { data, status, seq, round, createdAt } = event;
	return (
		<div className={styles.stack}>
			<div>
				<strong>{statusName(status)}</strong> · 第 {round} 轮 · #{seq}
			</div>
			<div className={styles.note}>{time(createdAt)}</div>
			{typeof data.person === "string" && <div>决定人　{data.person}</div>}
			{typeof data.note === "string" && <Field label="依据" value={data.note} />}
			{typeof data.text === "string" && <Field label="回报" value={data.text} />}
			{Object.keys(data).length > 0 && (
				<details>
					<summary>完整事件数据</summary>
					<div className={styles.raw}>{JSON.stringify(data, null, 2)}</div>
				</details>
			)}
		</div>
	);
}

type DecisionProps = Pick<Props, "run" | "busy"> & {
	task: Assignment;
	onDecision: (message: string) => void;
};

function Decision({ task, run, busy, onDecision }: DecisionProps) {
	const [note, setNote] = useState("");
	const [choice, choose] = useState<boolean>();
	const [error, setError] = useState("");
	const [saving, setSaving] = useState(false);
	const [saved, setSaved] = useState(false);
	const input = useRef<HTMLTextAreaElement>(null);
	const confirmation = useRef<HTMLFieldSetElement>(null);
	const returnFocus = useRef(false);
	useEffect(() => {
		if (choice !== undefined) confirmation.current?.focus();
		else if (returnFocus.current) {
			input.current?.focus();
			returnFocus.current = false;
		}
	}, [choice]);
	const blocked = busy || saving || saved || !task.report;
	const action = choice ? "批准" : "拒绝";

	function prepare(approve: boolean) {
		if (!note.trim() || note.includes("\0") || !note.isWellFormed()) {
			setError("请填写有效的具体审批依据。");
			input.current?.focus();
			return;
		}
		setError("");
		choose(approve);
	}

	function cancel() {
		returnFocus.current = true;
		choose(undefined);
	}

	async function confirm(approve: boolean) {
		if (blocked) return;
		setSaving(true);
		try {
			await run({ kind: "decide", id: task.id, round: task.round, approve, note: note.trim() });
			setSaved(true);
			onDecision(`${task.title} · 第 ${task.round} 轮已${action}，依据已记录。`);
		} catch (reason) {
			setError(`${reason instanceof Error ? reason.message : "审批提交失败。"} 请核对任务状态和轮次后再决定。`);
			cancel();
		} finally {
			setSaving(false);
		}
	}

	if (!task.report) return <p role="alert">缺少审批请求，请刷新核对回报。</p>;
	if (saved) return <p>已{action}，等待更新任务状态。</p>;
	return (
		<section className={styles.entry}>
			<label>
				审批依据（必填）
				<textarea
					required
					rows={3}
					ref={input}
					value={note}
					disabled={saving || choice !== undefined}
					onChange={(event) => {
						setNote(event.target.value);
						setError("");
					}}
				/>
			</label>
			{error && <p role="alert">{error}</p>}
			{choice === undefined ? (
				<div className={styles.row}>
					<Button disabled={blocked} onClick={() => prepare(true)}>
						批准
					</Button>
					<Button disabled={blocked} onClick={() => prepare(false)}>
						拒绝
					</Button>
				</div>
			) : (
				<fieldset
					className={styles.stack}
					ref={confirmation}
					tabIndex={-1}
					aria-label="确认审批"
					onKeyDown={(event) => {
						if (event.nativeEvent.isComposing) return;
						if (event.key === "Escape" && !saving) {
							event.preventDefault();
							event.stopPropagation();
							cancel();
						}
						if (event.repeat && (event.key === "Enter" || event.key === " ")) event.preventDefault();
					}}
				>
					<strong>
						确认{action}「{task.title}」第 {task.round} 轮的请求？
					</strong>
					<p>{choice ? "总管需主动续派，工作才会继续。" : "拒绝后该委托不能续派。"}</p>
					<Field label="将记录的依据" value={note.trim()} />
					<div className={styles.row}>
						<Button disabled={saving} onClick={cancel}>
							取消
						</Button>
						<Button disabled={blocked} onClick={() => confirm(choice)}>
							确认{action}
						</Button>
					</div>
				</fieldset>
			)}
		</section>
	);
}
