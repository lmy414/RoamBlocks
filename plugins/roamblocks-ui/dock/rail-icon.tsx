// 16 格坐标中，常用图标的外轮廓留出约一格空白，适配 A 的 13 px 图标盒。
const paths = {
	folder:
		"M1.5 12.5V3.5Q1.5 2.5 2.5 2.5H6L8 4.5H13.5Q14.5 4.5 14.5 5.5V12.5Q14.5 13.5 13.5 13.5H2.5Q1.5 13.5 1.5 12.5Z",
	terminal: "M2 3.5L6.5 8L2 12.5M8.5 12.5H14",
	branch:
		"M4 5.5V10.5M4 9C4 6 12 9 12 5.5M2 3.5A2 2 0 1 0 6 3.5A2 2 0 1 0 2 3.5M10 3.5A2 2 0 1 0 14 3.5A2 2 0 1 0 10 3.5M2 12.5A2 2 0 1 0 6 12.5A2 2 0 1 0 2 12.5",
	board: "M1.5 3Q1.5 2 2.5 2H13.5Q14.5 2 14.5 3V13Q14.5 14 13.5 14H2.5Q1.5 14 1.5 13ZM6 5V11M10 5V8",
	person: "M5 4.5A3 3 0 1 0 11 4.5A3 3 0 1 0 5 4.5M2 14.5C2 8 14 8 14 14.5",
	steps: "M1.5 12.5H5.5V8H10V3.5H14.5",
	more: "M1.5 8H3.5M7 8H9M12.5 8H14.5",
	panel: "M1.5 3Q1.5 2 2.5 2H13.5Q14.5 2 14.5 3V13Q14.5 14 13.5 14H2.5Q1.5 14 1.5 13ZM10 2V14",
	collapse: "M5.5 2.5L11 8L5.5 13.5",
	expand: "M10.5 2.5L5 8L10.5 13.5",
};

export type RailIconName = keyof typeof paths;

export function RailIcon({ name }: { name: RailIconName }) {
	return (
		<svg
			aria-hidden="true"
			focusable="false"
			data-rb-rail-icon={name}
			viewBox="0 0 16 16"
			fill="none"
			stroke="currentColor"
			strokeWidth={1.5}
			strokeLinecap="round"
			strokeLinejoin="round"
		>
			<path d={paths[name]} />
		</svg>
	);
}
