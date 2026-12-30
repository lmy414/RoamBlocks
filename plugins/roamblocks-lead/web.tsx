import { Button } from "@earendil-works/elanor-react";
import {
	type Context,
	defineFacet,
	idOf,
	MyMarks,
	mayMake,
	PI_WORKSPACE,
	type SelectionRow,
	type SessionId,
	sessionOf,
	type ThingListRow,
	Translations,
	type WorkspaceId,
} from "@earendil-works/pi-roam/v1";
import { InstructionsKind } from "@earendil-works/pi-roam/v1/prompt";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import {
	ErrorLine,
	PersonIcon,
	pageHold,
	plugin,
	SheetFrame,
	SmartToyIcon,
	useAction,
	useComponent,
	useHeld,
	useLinks,
	useMakeIn,
	useMe,
	usePageSlot,
	usePageView,
	useSelection,
	useSheet,
	useThing,
	useThings,
	useWatch,
	useWorkspace,
} from "@earendil-works/pi-roam/v1/web";
import {
	CodingRailActions,
	CodingRailSections,
	type RailModel,
	type RailRow,
	RailRowView,
} from "@earendil-works/pi-roam/v1/web/coding";
import {
	type ComposerButtonProps,
	composerPart,
	SessionParts,
	sidePart,
} from "@earendil-works/pi-roam/v1/web/transcript";
import { Component, type ReactNode, useEffect, useState } from "react";
import { AssistantEntry, AssistantWelcome, BotsList } from "./assistant.tsx";
import { Bot, Bots } from "./bots.ts";
import styles from "./lead.module.css";
import { leadPlugin } from "./plugin.ts";
import { sections } from "./profile.ts";

const web = plugin(leadPlugin.name);
const messages = leadPlugin.messages({
	en: { title: "Lead", markBot: "Keep as BOT", unmarkBot: "Remove from BOTs" },
	"zh-Hans": { title: "总管", markBot: "设为 BOT", unmarkBot: "取消 BOT" },
});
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
	self.contribute(CodingRailSections, [
		{ slot: "header", order: 0, part: leadPlugin.id("entry"), component: LeadRail },
		{ slot: "body", order: 5, part: leadPlugin.id("bots"), component: BotsSection },
	]);
	self.contribute(CodingRailActions, [
		{
			id: leadPlugin.id("mark-bot"),
			title: messages.message("markBot"),
			order: 75,
			icon: SmartToyIcon,
			appliesTo: (row) => isSession(row) && !isBot(row),
			run: (row, ctx) => setBot(row, true, ctx),
		},
		{
			id: leadPlugin.id("unmark-bot"),
			title: messages.message("unmarkBot"),
			order: 76,
			icon: SmartToyIcon,
			appliesTo: (row) => isSession(row) && isBot(row),
			run: (row, ctx) => setBot(row, false, ctx),
		},
	]);
	pageHold(self, BotMarksHold);
	composerPart(self, { slot: "below", part: leadPlugin.id("greeting"), component: LeadGreeting });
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

class Guard extends Component<{ children: ReactNode; quiet?: boolean }, { failed: boolean }> {
	state = { failed: false };
	static getDerivedStateFromError() {
		return { failed: true };
	}
	render() {
		return this.state.failed ? (
			this.props.quiet ? null : (
				<p role="alert">总管面板暂不可用，请继续使用会话聊天。</p>
			)
		) : (
			this.props.children
		);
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
	return <Ready>{(pi) => <Binding pi={pi} session={session} />}</Ready>;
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

// Only read a binding after the person and Pi have been identified.
function Ready({ children }: { children: (pi: WorkspaceId) => ReactNode }) {
	const me = useMe();
	const root = useWorkspace(PI_WORKSPACE, ["info"]);
	const info = root.kind === "ready" ? root.held.data.info : undefined;
	return me?.kind === "person" && info?.present ? children(info.workspace) : null;
}
export function LeadRail() {
	return (
		<Guard>
			<Ready>{(pi) => <Launch pi={pi} />}</Ready>
		</Guard>
	);
}
function Launch({ pi }: { pi: WorkspaceId }) {
	const [lead, setLead] = usePageSlot(binding, pi);
	const links = useLinks();
	const sheet = useSheet();
	const page = usePageView();
	const here = page.kind === "app" || page.kind === "target" ? page.path.at(-1) : undefined;
	const current = here?.present && here.kind === SessionWorkspace.name ? sessionOf(here.workspace) : undefined;
	const manage = () => sheet.open("lead");
	const open = () => (lead ? links.open({ kind: "workspace", workspace: lead }) : manage());
	const Entry = useComponent(AssistantEntry);
	return (
		<>
			{Entry ? (
				<Entry bound={!!lead} open={open} manage={manage} />
			) : (
				<Button hierarchy="tertiary" onClick={manage}>
					个人总管
				</Button>
			)}
			{sheet.isOpen("lead") && (
				<SheetFrame title="个人总管" onClose={sheet.close}>
					{lead ? (
						<>
							<Button onClick={open}>打开总管会话</Button>
							<LeadPanel session={lead} />
						</>
					) : (
						<>
							<NewLead
								pi={pi}
								onMade={(session) => {
									setLead(session);
									links.open({ kind: "workspace", workspace: session });
								}}
							/>
							{current && <LeadPanel session={current} />}
						</>
					)}
				</SheetFrame>
			)}
		</>
	);
}
function NewLead({ pi, onMade }: { pi: WorkspaceId; onMade: (session: SessionId) => void }) {
	const root = useWorkspace(pi, []);
	const action = useAction();
	const can = root.kind === "ready" ? root.held.can : undefined;
	const makes = useWatch(can?.present?.makes);
	const make = can?.make;
	if (!make || !makes || !mayMake(makes, SessionWorkspace)) return <p>请打开一个已有会话，再设为总管。</p>;
	return (
		<div className={styles.stack}>
			<p>
				在这台电脑上新建私人会话，使用独立的临时目录。不会自动发消息。建好后，在会话的「＋ → 总管」里逐项创建档案。
			</p>
			<Button
				pending={action.pending}
				onClick={() =>
					action.run(async (ctx) => {
						const result = await make.makeWorkspace(
							{ name: "个人总管", kind: SessionWorkspace.name, input: { shared: false, location: null } },
							ctx,
						);
						onMade(sessionOf(result.workspace));
					})
				}
			>
				新建私人总管
			</Button>
			<ErrorLine text={action.error} />
		</div>
	);
}
export function LeadGreeting({ where }: ComposerButtonProps) {
	if (!where.session || !where.conversation) return null;
	const session = where.session;
	return (
		<Guard quiet>
			<Ready>{(pi) => <Greeting pi={pi} session={session} />}</Ready>
		</Guard>
	);
}
function Greeting({ pi, session }: { pi: WorkspaceId; session: SessionId }) {
	const [lead] = usePageSlot(binding, pi);
	return session === lead ? <AssistantWelcome /> : null;
}

// The BOTs: the sessions the person marked, listed above the rail's own tree. The look belongs to the interface
// plugin when it is on (its `bots-list` token); without it the marked sessions are rail rows as Pinned's are.

/** A marked session's rail row: present, naming only its parent, as a Selection's row does. */
function railRowOf(bot: SelectionRow<WorkspaceId>): RailRow {
	return {
		kind: "workspace",
		workspace: bot.row,
		workspaceKind: bot.kind,
		name: bot.name,
		path: [bot.parent, bot.row],
		presence: {
			kind: "present",
			touchedAt: bot.touchedAt,
			attention: bot.attention,
			summary: bot.summary,
			marks: bot.marks,
		},
		access: undefined,
	};
}

export function BotsSection({ root, model }: { readonly root: WorkspaceId; readonly model: RailModel }) {
	const list = useSelection(Bots, { workspace: root });
	const List = useComponent(BotsList);
	const bots = list.kind === "ready" ? list.rows : [];
	return (
		<Guard quiet>
			{List ? (
				<List model={model} bots={bots} state={list.kind} />
			) : list.kind === "ready" ? (
				<div className={styles.stack} data-lead-bots="">
					<p className={styles.note}>BOT</p>
					{bots.length === 0 ? (
						<p className={styles.note} data-lead-bots-empty="">
							还没有 BOT。在会话的 ⋯ 菜单里选「设为 BOT」。
						</p>
					) : (
						bots.map((bot) => <RailRowView key={bot.row} model={model} row={railRowOf(bot)} />)
					)}
				</div>
			) : null}
		</Guard>
	);
}

function isSession(row: RailRow): row is RailRow & { readonly kind: "workspace" } {
	return row.kind === "workspace" && row.workspaceKind === SessionWorkspace.name;
}

function isBot(row: RailRow): boolean {
	return row.kind === "workspace" && row.presence.kind === "present" && row.presence.marks[Bot.name] === true;
}

/** The person's own marks, held once for the page, for the row menus' items. */
let marks:
	| {
			set(
				args: { workspace: WorkspaceId; row: WorkspaceId; mark: string; value: boolean },
				ctx: Context,
			): Promise<null>;
	  }
	| undefined;

export function BotMarksHold() {
	const held = useHeld(MyMarks, {}, []);
	useEffect(() => {
		marks = held.kind === "ready" ? held.held.plain : undefined;
		return () => {
			marks = undefined;
		};
	}, [held]);
	return null;
}

/** A row menu's item: sets or clears the BOT mark on a session. A refusal shows above the menu's items. */
async function setBot(row: RailRow, value: boolean, ctx: Context): Promise<void> {
	if (row.kind !== "workspace") return;
	if (marks === undefined) throw new Error("BOT 标记暂不可用，请稍后再试。");
	await marks.set({ workspace: row.workspace, row: row.workspace, mark: Bot.name, value }, ctx);
}
