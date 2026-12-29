// Private child-process messages. Never accept a folder or an identity from the browser or model.
export type Assignment = {
	owner: string;
	task: string;
	worker: string;
	round: number;
	project: string;
	bot: string;
	folder: string;
	issue: number;
	session?: string;
	automated: boolean;
};
export type RoomRequest = Assignment & {
	op: "create" | "recover" | "run" | "archive" | "check";
	input?: string;
	restore?: boolean;
};
export type RoomResult = {
	session?: string;
	archived?: boolean;
	retryAt?: number;
	report?: { text: string; failed: boolean; submission: string };
};
export type ProjectCall = {
	op: "list" | "read" | "change" | "check";
	path: string;
	before?: string;
	after?: string;
	offset?: number;
};
export type RoomPort = (request: RoomRequest) => Promise<RoomResult>;
