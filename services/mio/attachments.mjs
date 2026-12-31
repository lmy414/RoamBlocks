import { arr, check, Fault, int, nullable, obj, str } from "./schema.mjs";

export const storageLimits = { maxFiles: 20, maxFileBytes: 4194304, maxTotalBytes: 4194304 };
const storageSchema = obj({ maxFiles: int(1), maxFileBytes: int(1), maxTotalBytes: int(1) });
const nativeSchema = obj({
	mimeTypes: arr(str(120)),
	maxItems: int(1),
	maxBytesPerItem: int(1),
	maxBytesTotal: int(1),
	maxLinesPerItem: int(1),
	maxNameLength: int(1),
});
export const attachmentSchema = obj({ storage: storageSchema, runtime: nullable(nativeSchema) });
export function attachmentCapabilities(runtime) {
	return { storage: storageLimits, runtime: runtime?.attachmentLimits ?? null };
}
export function files(store, item) {
	return (item.attachments ?? []).map((id) => {
		const file = store.get("attachment", id, item.projectId);
		check(file.sessionId === item.sessionId, "附件归属不符", "FORBIDDEN");
		const bytes = store.db.prepare("SELECT bytes FROM attachments WHERE id=?").get(id).bytes;
		return { id, name: file.name, mime: file.mime, data: Buffer.from(bytes).toString("base64") };
	});
}
export function validateForSend(runtime, items) {
	if (!items.length || !runtime?.validateAttachments) return;
	try {
		const result = runtime.validateAttachments(items);
		check(result === undefined, "附件校验未完成", "UNAVAILABLE");
	} catch (error) {
		if (error?.beforeSubmit === true && ["INVALID_ARGUMENT", "LIMIT"].includes(error.code))
			throw new Fault(error.code, error.message);
		throw new Fault("UNAVAILABLE", "无法核实附件适用范围");
	}
}
