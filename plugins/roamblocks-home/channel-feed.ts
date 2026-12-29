import type { Task, View } from "./contract.ts";

type Report = Task["steps"][number];
export type TaskCard = { task: Task; reports: Map<number, Report> };
type Row = { key: string; message?: View["messages"][number]; task?: Task; card?: TaskCard };
const prefix = "执行回报\n";

function cardFor(task: Task): TaskCard {
	const reports = new Map<number, Report>();
	if (!task.delivery) return { task, reports };
	const steps = task.steps.filter((step) => {
		if (!step.text.startsWith(prefix)) return true;
		reports.set(step.round, { ...step, text: step.text.slice(prefix.length) });
		return false;
	});
	return { task: { ...task, steps }, reports };
}

// Only the filtered task views include standalone automation cards. Never synthesize a chat message.
export function taskFeed({ tasks, messages }: Pick<View, "tasks" | "messages">, scope: string) {
	const cards = new Map<string, TaskCard>();
	const automated = new Set<string>();
	for (const task of tasks) {
		if (task.delivery?.automation) {
			automated.add(task.id);
			if (!scope) continue;
		}
		if (
			scope &&
			scope !== "all" &&
			scope !== `t${task.id}` &&
			scope !== `b${task.botId}` &&
			scope !== `p${task.projectId}`
		)
			continue;
		cards.set(task.id, cardFor(task));
	}
	const rows: Row[] = [];
	const anchors = new Map<string, Row>();
	messages.forEach((message, index) => {
		const card = message.task ? cards.get(message.task) : undefined;
		if (scope && !card) return;
		// Older books may also have a worker message for the same round. Prefer the recorded step.
		if (card?.task.delivery && message.author === "worker") {
			const round = message.round ?? card.task.round;
			if (card.reports.has(round)) return;
			if (card.task.delivery.automation) card.reports.set(round, { round, at: message.at, text: message.text });
		}
		if (message.task && automated.has(message.task)) return;
		const row = { key: `${message.at}-${index}`, message, task: card?.task };
		rows.push(row);
		if (
			card &&
			message.author !== "bunny" &&
			(message.author === "owner" || !card.task.delivery || !anchors.has(card.task.id))
		)
			anchors.set(card.task.id, row);
	});
	for (const [id, card] of cards) {
		const anchor = anchors.get(id);
		if (anchor) anchor.card = card;
		else if (scope && card.task.delivery?.automation) rows.push({ key: `task-${id}`, card });
	}
	return rows;
}
