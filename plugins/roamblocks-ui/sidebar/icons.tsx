import { EditIcon, SearchIcon, ViewColumn2Icon } from "@earendil-works/pi-roam/v1/web";

const standard = { width: ViewColumn2Icon, search: SearchIcon, new: EditIcon };

const outlines = {
	width: (
		<>
			<rect x="2.1" y="2" width="11.8" height="12" rx="1.5" />
			<path d="M5.5 3.4V3.7 M5.5 6.2V6.7 M5.5 9.3V9.8 M5.5 12.3V12.6" />
		</>
	),
	search: (
		<>
			<circle cx="6.9" cy="6.9" r="4.85" />
			<path d="M10.6 10.6L14 14" />
		</>
	),
	new: (
		<>
			<path d="M8 2.4H3.6Q2 2.4 2 4V12.4Q2 14 3.6 14H12Q13.6 14 13.6 12.4V8" />
			<path d="M6 10L6.65 7.35L12.2 1.8Q13.1 0.9 14.15 1.95Q15.1 2.9 14.2 3.8L8.65 9.35Z" />
		</>
	),
};

export function RailIcon({ kind, layout }: { kind: keyof typeof standard; layout: string | undefined }) {
	if (layout !== "A") {
		const Icon = standard[kind];
		return <Icon aria-hidden="true" />;
	}
	return (
		<svg
			data-rb-rail-icon={kind}
			aria-hidden="true"
			focusable="false"
			viewBox="0 0 16 16"
			fill="none"
			stroke="currentColor"
			strokeLinecap="round"
			strokeLinejoin="round"
		>
			{/* 按钮配方给外层 SVG 设置线宽，内层独立控制三枚图标的笔画。 */}
			<g strokeWidth="1.2">{outlines[kind]}</g>
		</svg>
	);
}
