import { Button } from "@earendil-works/elanor-react";
import {
	defineFacet,
	idOf,
	PI_WORKSPACE,
	type SessionId,
	type ThingListRow,
	Translations,
	type WorkspaceId,
} from "@earendil-works/pi-roam/v1";
import { InstructionsKind } from "@earendil-works/pi-roam/v1/prompt";
import {
	ErrorLine,
	PersonIcon,
	plugin,
	useAction,
	useLinks,
	useMakeIn,
	useMe,
	usePageSlot,
	useThing,
	useThings,
	useWorkspace,
} from "@earendil-works/pi-roam/v1/web";
import { SessionParts, sidePart } from "@earendil-works/pi-roam/v1/web/transcript";
import { Component, type ReactNode, useState } from "react";
import styles from "./lead.module.css";
import { leadPlugin } from "./plugin.ts";
import { sections } from "./profile.ts";

const web = plugin(leadPlugin.name);
const messages = leadPlugin.messages({ en: { title: "总管" } });
const binding = web.pageSlot<SessionId | null>("binding", {
	initial: null,
	stored: {
		version: 1,
		parse: (value) =>
			typeof value === "string" && /^[\da-f]{8}-(?:[\da-f]{4}-){3}[\da-f]{12}$/i.test(value)
				? (value as SessionId)
				: null,
	},
});
const layouts = ["A", "B", "C"] as const;
const labels = { A: "长卷", B: "折叠", C: "分栏" };
const layoutSlot = web.pageSlot<(typeof layouts)[number]>("layout", {
	initial: "A",
	stored: { version: 1, parse: (value) => layouts.find((item) => item === value) },
});

export default defineFacet((_host, self) => {
	self.contribute(SessionParts, [
		sidePart({
			token: web.sidePart<undefined>("lead"),
			title: messages.message("title"),
			icon: PersonIcon,
			component: LeadPanel,
		}),
	]);
	self.contribute(Translations, messages.translations);
});

class Guard extends Component<{ children: ReactNode }, { failed: boolean }> {
	state = { failed: false };
	static getDerivedStateFromError() {
		return { failed: true };
	}
	render() {
		return this.state.failed ? <p role="alert">总管面板暂不可用，请继续使用会话聊天。</p> : this.props.children;
	}
}

export function LeadPanel({ session }: { session: SessionId }) {
	return (
		<Guard key={session}>
			<div data-lead="" className={styles.pane}>
				<Identity session={session} />
			</div>
		</Guard>
	);
}

function Identity({ session }: { session: SessionId }) {
	const me = useMe();
	const root = useWorkspace(PI_WORKSPACE, ["info"]);
	const info = root.kind === "ready" ? root.held.data.info : undefined;
	if (!me || root.kind === "loading") return <>正在读取总管入口…</>;
	if (me.kind !== "person" || !info?.present) return <>无法确认当前账号或 Pi。</>;
	return <Binding key={me.person} pi={info.workspace} session={session} />;
}

function Binding({ pi, session }: { pi: WorkspaceId; session: SessionId }) {
	const [lead, setLead] = usePageSlot(binding, pi);
	const links = useLinks();
	const here = lead === session;
	return (
		<>
			<div className={styles.row}>
				<strong>{here ? "总管档案" : "个人总管"}</strong>
				{lead && !here && (
					<Button data-lead-return="" onClick={() => links.open({ kind: "workspace", workspace: lead })}>
						返回总管
					</Button>
				)}
			</div>
			{!lead ? (
				<>
					<div className={styles.note}>建议选择私人会话。绑定只在本机记住入口，不会自动创建指令。</div>
					<Button data-lead-bind="" onClick={() => setLead(session)}>
						设当前会话为总管
					</Button>
				</>
			) : (
				<>
					{here && <Profile session={session} />}
					<details>
						<summary>更换总管</summary>
						<div className={styles.note}>
							解绑只移除本机入口，不删除旧会话的指令。旧指令仍然生效，请先在旧会话设置中停用。解绑后可在其他会话重新指定。
						</div>
						<Button density="compact" hierarchy="tertiary" onClick={() => setLead(null)}>
							解除本机绑定
						</Button>
					</details>
				</>
			)}
		</>
	);
}

type Section = (typeof sections)[number];
function Profile({ session }: { session: SessionId }) {
	const [layout, choose] = usePageSlot(layoutSlot, session);
	const [selected, select] = useState(0);
	const list = useThings(session, { kind: InstructionsKind, from: "here" });
	const links = useLinks();
	return (
		<>
			<div className={styles.row}>
				{layouts.map((id) => (
					<Button
						key={id}
						density="compact"
						data-lead-layout={id}
						aria-pressed={layout === id}
						hierarchy={layout === id ? "secondary" : "tertiary"}
						onClick={() => choose(id)}
					>
						{id} {labels[id]}
					</Button>
				))}
			</div>
			<div className={styles.note}>创建后仅用作本会话指令。共享会话中有权限的成员能查看档案，请勿填写密钥。</div>
			{list.kind === "ready" ? (
				<div className={layout === "C" ? styles.split : styles.stack} data-lead-view={layout}>
					{layout === "C" && (
						<div className={styles.stack}>
							{sections.map(({ name }, index) => (
								<Button
									key={name}
									density="compact"
									hierarchy={selected === index ? "secondary" : "tertiary"}
									aria-pressed={selected === index}
									onClick={() => select(index)}
								>
									{name.split("·")[1]}
								</Button>
							))}
						</div>
					)}
					{sections.map((section, index) => {
						if (layout === "C" && index !== selected) return null;
						const rows = list.rows.filter((row) => row.from === null && row.name === section.name);
						const content =
							rows.length > 1 ? (
								<>存在同名指令，请在会话设置中核对。</>
							) : rows[0] ? (
								<Existing key={rows[0].thing} session={session} row={rows[0]} />
							) : (
								<Create key={section.name} session={session} section={section} />
							);
						return layout === "B" ? (
							<details key={section.name}>
								<summary>
									{section.name} · {rows.length ? "已创建" : "模板"}
								</summary>
								{content}
							</details>
						) : (
							<section key={section.name} className={styles.stack}>
								<strong>{section.name}</strong>
								{content}
							</section>
						);
					})}
				</div>
			) : (
				<output>{list.kind === "loading" ? "正在读取指令…" : "无法读取指令，请检查会话权限。"}</output>
			)}
			<Button
				hierarchy="tertiary"
				density="compact"
				onClick={() => links.open({ kind: "workspace", workspace: session }, { kind: "settings" })}
			>
				会话设置
			</Button>
		</>
	);
}

function Create({ session, section }: { session: SessionId; section: Section }) {
	const make = useMakeIn();
	const action = useAction();
	const { name, text } = section;
	return (
		<div className={styles.stack}>
			<div className={styles.note}>模板 · 尚未创建</div>
			<div className={styles.body}>{text}</div>
			<Button
				density="compact"
				data-lead-create={name}
				aria-label={`创建${name}`}
				pending={action.pending}
				onClick={() => action.run((ctx) => make(session, InstructionsKind, { name, input: { text } }, ctx))}
			>
				用模板创建
			</Button>
			<ErrorLine text={action.error} />
		</div>
	);
}

function Existing({ session, row }: { session: SessionId; row: ThingListRow }) {
	const links = useLinks();
	const hold = useThing(InstructionsKind, session, idOf(InstructionsKind, row), ["text"]);
	return (
		<div className={styles.stack}>
			{row.hidden && <div className={styles.note}>已停用</div>}
			<div className={styles.body}>
				{hold.kind === "ready"
					? hold.held.data.text || "（空白）"
					: hold.kind === "loading"
						? "读取中…"
						: "暂时无法读取"}
			</div>
			<Button
				density="compact"
				data-lead-edit={row.name}
				aria-label={`打开${row.name}设置`}
				onClick={() => links.open({ kind: "thing", workspace: session, thing: row.thing }, { kind: "settings" })}
			>
				{row.ticks.includes("edit") ? "编辑指令" : "查看设置"}
			</Button>
		</div>
	);
}
