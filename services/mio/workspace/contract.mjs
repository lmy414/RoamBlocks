const object = (properties, optional = []) => ({
	type: "object",
	properties,
	required: Object.keys(properties).filter((key) => !optional.includes(key)),
	additionalProperties: false,
});
const string = (maxLength, minLength = 1) => ({ type: "string", minLength, maxLength });
const integer = (minimum, maximum) => ({ type: "integer", minimum, maximum });
const enumeration = (...values) => ({ type: "string", enum: values });
const array = (items, maxItems) => ({ type: "array", items, maxItems });
const union = (...anyOf) => ({ anyOf });
const bool = { type: "boolean" };
const id = string(64);
const path = string(1024);
const seq = integer(0, Number.MAX_SAFE_INTEGER);
const version = { type: "string", pattern: "^[a-f0-9]{64}$" };
const expected = union(version, { type: "null" });
const target = { rootId: id, path };
const chunk = string(1398104, 0);
const size = integer(0, 8 * 1024 * 1024);
const file = object({ version, size });
const entry = object({ name: string(255), kind: enumeration("file", "directory"), size: seq, version }, [
	"version",
]);
const done = object({ ok: bool });
const read = "workspace.files.read";
const write = "workspace.files.write";
const browser = "workspace.browser";
const terminal = "workspace.terminal";
const method = (capability, params, result, write = false) => ({ capability, params, result, write });
const change = (params, result = done) => method(write, params, result, true);
const session = (capability, params, result = done) => method(capability, params, result, true);
const terminalSize = { cols: integer(10, 400), rows: integer(2, 200) };
const terminalInfo = object({
	id,
	rootId: id,
	...terminalSize,
	status: enumeration("running", "exited"),
	seq,
});
const viewport = { width: integer(160, 1920), height: integer(100, 1080) };
const url = string(2048);
const tab = object({ id, url, ...viewport, seq });
const pointer = { x: integer(0, 1919), y: integer(0, 1079), modifiers: integer(0, 15) };
const input = union(
	object(
		{
			type: enumeration("move", "down", "up"),
			...pointer,
			button: enumeration("left", "right", "middle", "none"),
			buttons: integer(0, 7),
			clickCount: integer(0, 3),
		},
		["modifiers", "buttons", "clickCount", "button"],
	),
	object(
		{ type: enumeration("wheel"), ...pointer, deltaX: integer(-5000, 5000), deltaY: integer(-5000, 5000) },
		["modifiers"],
	),
	object(
		{
			type: enumeration("keyDown", "keyUp"),
			key: string(32),
			code: string(32),
			keyCode: integer(0, 255),
			modifiers: integer(0, 15),
			text: string(32, 0),
		},
		["modifiers", "text"],
	),
	object({
		type: enumeration("composition"),
		text: string(2048, 0),
		start: integer(0, 2048),
		end: integer(0, 2048),
	}),
	object({ type: enumeration("commit"), text: string(2048, 0) }),
);
export const contract = {
	methods: {
		"workspace.roots": method(read, object({}), array(object({ rootId: id, name: string(255) }), 256)),
		"workspace.files.list": method(read, object({ ...target, path: string(1024, 0) }), array(entry, 4096)),
		"workspace.files.read": method(read, object(target), object({ version, size, text: string(1048576, 0) })),
		"workspace.files.download": method(
			read,
			object({ ...target, offset: size, version }, ["version"]),
			object({ version, size, offset: size, data: chunk, final: bool }),
		),
		"workspace.files.write": change(object({ ...target, expected, text: string(1048576, 0) }), file),
		"workspace.files.upload": change(
			object({ ...target, expected, uploadId: id, offset: size, data: chunk, final: bool }, ["uploadId"]),
			union(object({ uploadId: id, offset: size, final: bool }), object({ version, size, final: bool })),
		),
		"workspace.files.mkdir": change(object(target)),
		"workspace.files.rename": change(object({ ...target, to: path, expected: version })),
		"workspace.files.remove": change(object({ ...target, expected: version })),
		"workspace.files.diff": method(
			read,
			object({ ...target, text: string(1048576, 0) }),
			object({ version, patch: string(4194304, 0) }),
		),
		"workspace.terminal.open": session(terminal, object({ rootId: id, ...terminalSize }), terminalInfo),
		"workspace.terminal.list": method(terminal, object({}), array(terminalInfo, 8)),
		"workspace.terminal.input": session(terminal, object({ id, text: string(4096) })),
		"workspace.terminal.resize": session(terminal, object({ id, ...terminalSize }), terminalInfo),
		"workspace.terminal.stop": session(terminal, object({ id })),
		"workspace.browser.open": session(
			browser,
			object({ url, ...viewport, confirmOrigin: { ...bool, enum: [true] } }, ["confirmOrigin"]),
			tab,
		),
		"workspace.browser.list": method(browser, object({}), array(tab, 8)),
		"workspace.browser.navigate": session(
			browser,
			object({ id, action: enumeration("goto", "back", "forward", "reload"), url }, ["url"]),
			tab,
		),
		"workspace.browser.input": session(browser, object({ id, input })),
		"workspace.browser.resize": session(browser, object({ id, ...viewport }), tab),
		"workspace.browser.close": session(browser, object({ id })),
	},
	streams: {
		"workspace.terminal.output": {
			capability: terminal,
			params: object({ id, after: seq }),
			event: union(
				object({ type: enumeration("output"), id, seq, data: string(262144) }),
				object({ type: enumeration("gap"), id, seq }),
				object({ type: enumeration("exit"), id, seq, code: integer(-1, 2147483647) }),
			),
		},
		"workspace.browser.frames": {
			capability: browser,
			params: object({ id }),
			event: union(
				object({
					type: enumeration("frame"),
					id,
					seq,
					url,
					...viewport,
					format: enumeration("jpeg"),
					data: string(4194304),
				}),
				object({ type: enumeration("closed"), id, seq }),
			),
		},
	},
};

export function matches(schema, value) {
	if (schema.anyOf) return schema.anyOf.some((part) => matches(part, value));
	if (schema.enum) return schema.enum.includes(value);
	switch (schema.type) {
		case "null":
			return value === null;
		case "boolean":
			return typeof value === "boolean";
		case "integer":
			return Number.isSafeInteger(value) && value >= schema.minimum && value <= schema.maximum;
		case "string":
			return (
				typeof value === "string" &&
				value.length >= (schema.minLength ?? 0) &&
				value.length <= (schema.maxLength ?? Infinity) &&
				(!schema.pattern || new RegExp(schema.pattern).test(value))
			);
		case "array":
			return (
				Array.isArray(value) &&
				value.length <= schema.maxItems &&
				value.every((item) => matches(schema.items, item))
			);
		case "object":
			return (
				value !== null &&
				typeof value === "object" &&
				!Array.isArray(value) &&
				schema.required.every((key) => Object.hasOwn(value, key)) &&
				Object.keys(value).every(
					(key) => Object.hasOwn(schema.properties, key) && matches(schema.properties[key], value[key]),
				)
			);
		default:
			return false;
	}
}
