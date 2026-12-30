import { Button } from "@earendil-works/elanor-react";
import { defineFacet, type SessionId, Translations } from "@earendil-works/pi-roam/v1";
import { PersonIcon, plugin } from "@earendil-works/pi-roam/v1/web";
import { SessionParts, sidePart } from "@earendil-works/pi-roam/v1/web/transcript";
import { Activity, Component, type ReactNode, useState } from "react";
import { Approvals, Board } from "./board.tsx";
import { useManager } from "./client.ts";
import styles from "./desk.module.css";
import { Notebook } from "./notebook.tsx";
import { People } from "./people.tsx";
import { bunnyPlugin } from "./plugin.ts";

const title = "总管工作台";
const messages = bunnyPlugin.messages({
	en: { title },
	"zh-Hans": { title },
});

export default defineFacet((_host, self) => {
	self.contribute(SessionParts, [
		sidePart({
			token: plugin(bunnyPlugin.name).sidePart<undefined>("desk"),
			title: messages.message("title"),
			icon: PersonIcon,
			component: Desk,
		}),
	]);
	self.contribute(Translations, messages.translations);
});

const panels = {
	任务看板: Board,
	审批中心: Approvals,
	"项目 BOT": People,
	个人记忆: Notebook,
};
const layouts = { A: "分组", B: "紧凑", C: "分栏" };
type Tab = keyof typeof panels;
type Layout = keyof typeof layouts;

class Guard extends Component<{ children: ReactNode; name: string }, { failed: boolean }> {
	state = { failed: false };
	static getDerivedStateFromError() {
		return { failed: true };
	}
	render() {
		return this.state.failed ? (
			<p role="alert">{this.props.name}暂时无法显示。请重新打开工作台或继续使用会话聊天。</p>
		) : (
			this.props.children
		);
	}
}

export function Desk({ session }: { session: SessionId }) {
	return (
		<Guard key={session} name={title}>
			<Workbench session={session} />
		</Guard>
	);
}

function Workbench({ session }: { session: SessionId }) {
	const { data, busy, error, run, refresh } = useManager(session);
	const [tab, select] = useState<Tab>("任务看板");
	const [layout, arrange] = useState<Layout>("A");
	const [visitedNotebook, setVisitedNotebook] = useState(false);
	const Panel = panels[tab];
	const panelProps = { session, layout, busy: busy || !!error, run };
	return (
		<section aria-label={title} className={styles.desk}>
			<header className={styles.header}>
				<strong>{title}</strong>
				<output className={styles.sync}>{busy ? "正在同步…" : ""}</output>
				<Button density="compact" disabled={busy} onClick={refresh}>
					刷新
				</Button>
			</header>
			{error && <p role="alert">{error}</p>}
			{data?.enabled ? (
				<>
					<nav className={styles.row} aria-label="工作台面板">
						{(Object.keys(panels) as Tab[]).map((name) => (
							<Button
								key={name}
								density="compact"
								hierarchy={tab === name ? "secondary" : "tertiary"}
								aria-pressed={tab === name}
								onClick={() => {
									if (name === "个人记忆") setVisitedNotebook(true);
									select(name);
								}}
							>
								{name}
							</Button>
						))}
					</nav>
					<fieldset className={styles.row} aria-label="布局">
						{(Object.keys(layouts) as Layout[]).map((id) => (
							<Button
								key={id}
								density="compact"
								hierarchy={layout === id ? "secondary" : "tertiary"}
								aria-pressed={layout === id}
								onClick={() => arrange(id)}
							>
								{id} {layouts[id]}
							</Button>
						))}
					</fieldset>
					{tab !== "个人记忆" && (
						<div key={tab} className={styles.panel}>
							<Guard name={tab}>
								<Panel {...panelProps} data={data} />
							</Guard>
						</div>
					)}
					{visitedNotebook && (
						<Activity mode={tab === "个人记忆" ? "visible" : "hidden"}>
							<div className={styles.panel} inert={tab !== "个人记忆"}>
								<Guard name="个人记忆">
									<Notebook {...panelProps} data={data} />
								</Guard>
							</div>
						</Activity>
					)}
				</>
			) : data ? (
				<p>当前会话尚未启用总管。请在此会话的主对话中明确授权总管启用，完成后刷新工作台。</p>
			) : !error && !busy ? (
				<output>正在读取工作台…</output>
			) : null}
		</section>
	);
}
