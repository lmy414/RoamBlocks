// 运行时暂时不可达时保留服务，重连只创建适配器，不重复提交请求。
export function connectRuntime(factory, config, capabilities = {}) {
	let instance;
	let closed = false;
	let connecting;
	let next = 0;
	function connect() {
		if (closed || connecting || instance || Date.now() < next) return;
		connecting = Promise.resolve()
			.then(() => factory(config))
			.then(async (value) => {
				if (closed) await value.close();
				else instance = value;
			})
			.catch(() => {
				next = Date.now() + 3000;
			})
			.finally(() => {
				connecting = undefined;
			});
	}
	connect();
	return {
		attachmentLimits: capabilities.attachmentLimits,
		validateAttachments(items) {
			const validate = capabilities.validateAttachments ?? instance?.validateAttachments;
			if (!validate)
				throw Object.assign(new Error("附件能力不可用"), { code: "UNAVAILABLE", beforeSubmit: true });
			return validate(items);
		},
		status() {
			connect();
			return instance?.status() ?? { available: false, reason: "运行时暂不可用，等待连接" };
		},
		models() {
			return instance.models();
		},
		run(job, context) {
			return instance.run(job, context);
		},
		recover(job, context) {
			return instance.recover(job, context);
		},
		stop(job, context) {
			return instance.stop(job, context);
		},
		async close() {
			closed = true;
			await connecting;
			await instance?.close();
		},
	};
}
