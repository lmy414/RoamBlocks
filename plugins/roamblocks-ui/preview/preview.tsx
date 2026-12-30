import { Component, type ReactNode, useState } from "react";
import { ToneAvatar, ToneBadge, ToneButton, ToneInput, ToneScope } from "../shared/index.ts";
import styles from "./preview.module.css";

const bots = [
	{ name: "松风", status: "空闲" },
	{ name: "青禾", status: "整理中" },
	{ name: "白鹭", status: "待确认" },
	{ name: "星河天文观测记录整理助手", status: "已完成" },
];

const layouts = [
	{ label: "A 标准", style: styles.standard },
	{ label: "B 紧凑", style: styles.compact },
	{ label: "C 双行", style: styles.twoLine },
];

export class PreviewBoundary extends Component<{ children: ReactNode }, { failed: boolean }> {
	state = { failed: false };

	static getDerivedStateFromError() {
		return { failed: true };
	}

	render() {
		if (this.state.failed) {
			return <p role="alert">预览加载失败，请关闭此标签页后重新打开。</p>;
		}
		return this.props.children;
	}
}

export function Preview() {
	return (
		<PreviewBoundary>
			<BotList />
		</PreviewBoundary>
	);
}

function BotList() {
	const [layout, setLayout] = useState(layouts[0]);
	const [query, setQuery] = useState("");
	const [selected, setSelected] = useState(bots[0].name);
	const term = query.trim();
	const matches = bots.filter(({ name, status }) => name.includes(term) || status.includes(term));

	return (
		<ToneScope className={styles.panel}>
			<output className={styles.heading} aria-label="匹配数量">
				示例 BOT <ToneBadge>{matches.length}</ToneBadge>
			</output>
			<ToneInput
				className={styles.search}
				type="search"
				aria-label="搜索示例 BOT"
				placeholder="搜索名字或状态"
				value={query}
				onChange={(event) => setQuery(event.currentTarget.value)}
			/>
			<fieldset className={styles.layouts} aria-label="列表布局">
				{layouts.map((option) => (
					<ToneButton
						key={option.label}
						type="button"
						size="sm"
						variant={option === layout ? "secondary" : "ghost"}
						aria-pressed={option === layout}
						onClick={() => setLayout(option)}
					>
						{option.label}
					</ToneButton>
				))}
			</fieldset>
			{matches.length ? (
				<ul className={layout.style} aria-label="示例 BOT 列表">
					{matches.map(({ name, status }) => (
						<li key={name}>
							<button
								type="button"
								className={styles.row}
								aria-pressed={selected === name}
								onClick={() => setSelected(name)}
							>
								<span className={styles.avatar} aria-hidden="true">
									<ToneAvatar>{name[0]}</ToneAvatar>
								</span>
								<span className={styles.name} title={name}>
									{name}
								</span>
								<span className={styles.status}>{status}</span>
							</button>
						</li>
					))}
				</ul>
			) : (
				<p className={styles.status}>没有匹配的示例 BOT</p>
			)}
		</ToneScope>
	);
}
