type Bounds = { left: number; right: number; height: number };

// 百分比相对于标题内容盒，分栏和按钮的边界都以同一视口为基准。
export function titleCenter(group: Bounds, content: Bounds, minimumWidth: number) {
	const width = content.right - content.left;
	if (
		![group.left, group.right, group.height, content.left, content.right, content.height, minimumWidth].every(Number.isFinite) ||
		group.right <= group.left || group.height <= 0 || content.height <= 0 || width <= 0 || minimumWidth <= 0
	) return null;
	const center = (group.left + group.right) / 2 - content.left;
	const room = Math.min(center, width - center);
	// 左侧还要保留项目与会话名，中心列最多占到中心点左边空间的一半。
	if (center < minimumWidth || room * 2 < minimumWidth) return null;
	return center / width;
}
