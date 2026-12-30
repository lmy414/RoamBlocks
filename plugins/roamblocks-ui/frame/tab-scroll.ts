// 只移动标签带内部的横向滚动位置。留出 1px 容差处理缩放后的边缘取整。
type Edges = { left: number; right: number };

export function cutEdges(view: Edges, list: Edges) {
	const left = list.left < view.left - 1;
	const right = list.right > view.right + 1;
	if (left && right) return "left right";
	if (left) return "left";
	if (right) return "right";
	return null;
}

export function revealOffset(view: Edges, item: Edges) {
	// 视窗比整个标签更窄时保留尾端的关闭按钮。
	if (item.right - item.left > view.right - view.left) return item.right - view.right;
	if (item.left < view.left) return item.left - view.left;
	if (item.right > view.right) return item.right - view.right;
	return 0;
}
