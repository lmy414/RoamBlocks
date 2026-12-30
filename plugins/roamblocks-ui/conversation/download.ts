export function canDownload() {
	return (
		typeof Blob === "function" &&
		typeof URL.createObjectURL === "function" &&
		typeof URL.revokeObjectURL === "function" &&
		typeof HTMLAnchorElement !== "undefined" &&
		"download" in HTMLAnchorElement.prototype
	);
}

export function downloadText(text: string, name: string, mime: string) {
	const file = new Blob([text], { type: `${mime};charset=utf-8` });
	const link = document.createElement("a");
	const url = URL.createObjectURL(file);
	try {
		link.href = url;
		link.download = name;
		link.click();
	} finally {
		// 给浏览器留出读取文件的时间。即使列表回收了这行，也能释放地址。
		setTimeout(() => URL.revokeObjectURL(url), 1000);
	}
}

export function keepFocus(event: { preventDefault(): void }) {
	event.preventDefault();
}
