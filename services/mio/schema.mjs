export const str = (maxLength = 16000, minLength = 1) => ({ type: "string", minLength, maxLength });
export const id = { ...str(80), pattern: "^[a-zA-Z0-9_-]+$" };
export const int = (minimum = 0, maximum = Number.MAX_SAFE_INTEGER) => ({
	type: "integer",
	minimum,
	maximum,
});
export const bool = { type: "boolean" };
export const enumeration = (...values) => ({ enum: values });
export const nullable = (schema) => ({ anyOf: [schema, { type: "null" }] });
export const arr = (items, maxItems = 100) => ({ type: "array", items, maxItems });
export const obj = (properties, required = Object.keys(properties)) => ({
	type: "object",
	properties,
	required,
	additionalProperties: false,
});
export const page = (fields = {}) => obj({ ...fields, after: int(), limit: int(1, 100) }, []);
export const list = (item) => obj({ items: arr(item), next: nullable(int()) });
export const errors = {
	INVALID_ARGUMENT: 400,
	UNAUTHENTICATED: 401,
	FORBIDDEN: 403,
	NOT_FOUND: 404,
	CONFLICT: 409,
	LIMIT: 413,
	CANCELLED: 409,
	UNAVAILABLE: 503,
	INTERNAL: 500,
};
export class Fault extends Error {
	constructor(code, message, details) {
		super(message);
		this.code = code;
		this.details = details;
	}
}
export function check(condition, message = "请求参数无效", code = "INVALID_ARGUMENT") {
	if (!condition) throw new Fault(code, message);
}
export function failure(error) {
	if (error instanceof Fault && Object.hasOwn(errors, error.code))
		return { code: error.code, message: error.message, details: error.details };
	return { code: "INTERNAL", message: "服务操作失败" };
}
export function validate(schema, value, path = "params") {
	const invalid = () => {
		throw new Fault("INVALID_ARGUMENT", `${path} 不符合契约`);
	};
	if (schema.anyOf) {
		for (const candidate of schema.anyOf) {
			try {
				validate(candidate, value, path);
				return;
			} catch (e) {
				if (!(e instanceof Fault)) throw e;
			}
		}
		invalid();
	}
	if (schema.enum && !schema.enum.includes(value)) invalid();
	switch (schema.type) {
		case "object":
			if (!value || typeof value !== "object" || Array.isArray(value)) invalid();
			for (const key of schema.required ?? []) if (!Object.hasOwn(value, key)) invalid();
			for (const [key, item] of Object.entries(value)) {
				if (Object.hasOwn(schema.properties ?? {}, key))
					validate(schema.properties[key], item, `${path}.${key}`);
				else if (schema.additionalProperties === false) invalid();
				else if (typeof schema.additionalProperties === "object")
					validate(schema.additionalProperties, item, path);
			}
			break;
		case "array":
			if (!Array.isArray(value) || value.length < (schema.minItems ?? 0) || value.length > schema.maxItems)
				invalid();
			for (const item of value) validate(schema.items, item, `${path}[]`);
			break;
		case "string":
			if (
				typeof value !== "string" ||
				value.length < schema.minLength ||
				value.length > schema.maxLength ||
				(schema.pattern && !new RegExp(schema.pattern, "u").test(value))
			)
				invalid();
			break;
		case "integer":
		case "number":
			if (
				!Number.isFinite(value) ||
				(schema.type === "integer" && !Number.isSafeInteger(value)) ||
				value < schema.minimum ||
				value > schema.maximum
			)
				invalid();
			break;
		case "boolean":
			if (typeof value !== "boolean") invalid();
			break;
		case "null":
			if (value !== null) invalid();
			break;
		case undefined:
			break;
		default:
			invalid();
	}
}
export const methods = {};
export function register(
	method,
	description,
	params,
	result,
	handler,
	{ write = false, scope = "global", capability } = {},
) {
	if (Object.hasOwn(methods, method)) throw Error(`重复接口 ${method}`);
	methods[method] = { description, params, result, handler, write, scope, capability };
}
export const change = { write: true };
export const project = { scope: "project" };
export const projectChange = { scope: "project", write: true };
export const receipt = obj({ id });
export const revision = { id, revision: int(1) };
export const scoped = { scope: "optional" };
export const scopedChange = { scope: "optional", write: true };
