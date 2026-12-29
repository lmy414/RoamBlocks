// MiniMax-AI/minimax-code@83d6ef829e74471eef2ab0adfac9fad361c71967 (MIT, MiniMax.LICENSE).
// BunnyService.serialize, service/assignment/state/origin-routing.ts, AssignmentQueue.startPending.
// Durable assignment timestamps here are strictly increasing per round, even within one millisecond.
export class Serial {
	private operation: Promise<unknown> = Promise.resolve();
	async serialize<T>(run: () => Promise<T>): Promise<T> {
		const previous = this.operation;
		let release: (() => void) | undefined;
		this.operation = new Promise<void>((resolve) => {
			release = resolve;
		});
		await previous;
		try {
			return await run();
		} finally {
			release?.();
		}
	}
}
type SessionAssignment = { assignedAt: number; assignerSessionId: string };
type AssignmentReportState = "completed" | "failed";
export function sameAssignment(current: SessionAssignment | undefined, expected: SessionAssignment): boolean {
	return current?.assignedAt === expected.assignedAt && current.assignerSessionId === expected.assignerSessionId;
}

/**
 * A completion is news on every turn. A failure is news once: the same error repeated by later
 * turns of the same assignment would only make the assigner say "nothing new". A new follow-up
 * (new assignedAt) makes the same error news again. A round the restart cut off is news once for
 * its Turn: another restart does not report it again, a later interrupted round does.
 */
export function reportKey(
	assignment: SessionAssignment | undefined,
	signal: {
		readonly sessionId: string;
		readonly state: AssignmentReportState;
		readonly key: string;
		readonly detail?: string;
		readonly interrupted?: true;
	},
): string {
	const assignedAt = assignment?.assignedAt;
	if (signal.state !== "failed" || signal.interrupted || assignedAt === undefined) return signal.key;
	const error = ((signal.detail ?? "").split(/\r?\n/)[0] ?? "").trim().slice(0, 200);
	return `${signal.sessionId}:${assignedAt}:failed:${error}`;
}

export function nextPending<T extends { queuedAt: number; state: string }>(tasks: T[]) {
	return tasks.filter((t) => t.state === "queued").sort((a, b) => a.queuedAt - b.queuedAt)[0];
}
