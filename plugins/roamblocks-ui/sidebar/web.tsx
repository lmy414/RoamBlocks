import { SideNavigation } from "@earendil-works/elanor-react";
import { defineFacet, type WorkspaceId } from "@earendil-works/pi-roam/v1";
import { CodingApp, Project } from "@earendil-works/pi-roam/v1/coding";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import {
	CheckIcon,
	Components,
	componentOf,
	KeyboardArrowDownIcon,
	Menu,
	plugin,
	useAction,
	useComponent,
	useNarrowViewport,
	usePageView,
	usePopup,
	useSelection,
} from "@earendil-works/pi-roam/v1/web";
import { CodingRailSections, type RailModel, RailRowView } from "@earendil-works/pi-roam/v1/web/coding";
import { Component, type ReactNode, useState } from "react";
import { ToneButton, ToneScope, toneClass } from "../shared/index.ts";
import { type Filter, filters, groupRows } from "./groups.ts";
import { Header } from "./header.tsx";
import { navigation, Recent } from "./plugin.ts";
import { rowOf, type Session, SessionCell, type SessionRow, statusOf } from "./row.tsx";
import styles from "./sidebar.module.css";

type ListProps = {
	readonly model: RailModel;
	readonly bots: readonly Session[];
	readonly state: "loading" | "unavailable" | "failed" | "ready";
};

const BotsList = plugin("dev.roamblocks.shell").component<ListProps>("bots-list");

export default defineFacet((_host, self) => {
	self.contribute(Components, [componentOf(BotsList, Contacts, { replaces: true })]);
	self.contribute(CodingRailSections, [{ slot: "body", order: 6, part: navigation.id("scope"), component: Scope }]);
});

type SectionProps = { readonly model: RailModel; readonly root: WorkspaceId };

function Scope(props: SectionProps) {
	return (
		<Guard fallback={null}>
			<Navigation {...props} />
		</Guard>
	);
}

function Navigation({ model, root }: SectionProps) {
	const [scope, setScope] = useState<HTMLDivElement | null>(null);
	const narrow = useNarrowViewport();
	const [showTree, setShowTree] = useState(false);
	const [filter, setFilter] = useState<Filter>("recent");
	const [chosen, setChosen] = useState<WorkspaceId>();
	const page = usePageView();
	const path = page.kind === "app" || page.kind === "target" ? page.path : [];
	const level = model.source.useLevel(root, model.rootPath);
	const places = level.kind === "ready" ? model.level(level.value).places : [];
	const projects = places.filter(
		(row): row is SessionRow =>
			row.kind === "workspace" && row.workspaceKind === Project.name && row.presence.kind === "present",
	);
	const project = projects.find((row) => row.workspace === chosen);
	function showProjects() {
		const current = project ?? projects.find((row) => path.some((part) => part.workspace === row.workspace));
		if (current) model.toggle(current.workspace, true);
		setShowTree(true);
	}
	const Row = useComponent(RailRowView);
	if (narrow || !Row) return null;
	const controls = (
		<ToneScope className={styles.navigation} data-rb-controls="">
			<fieldset className={toneClass("segmented", styles.switcher)} aria-label="导航视图">
				<Segment active={!showTree} onClick={() => setShowTree(false)}>
					会话
				</Segment>
				<Segment active={showTree} onClick={showProjects}>
					项目
				</Segment>
			</fieldset>
			{!showTree && projects.length > 0 && (
				<Picker
					projects={projects}
					project={project}
					onChoose={(id) => {
						setChosen(id);
						setFilter("recent");
					}}
				/>
			)}
			{!showTree && <FilterMenu filter={filter} setFilter={setFilter} />}
		</ToneScope>
	);
	return (
		<ToneScope className={styles.scope} data-rb-view={showTree ? "projects" : "sessions"}>
			<div ref={setScope} className={styles.anchor}>
				{scope ? <Header scope={scope}>{controls}</Header> : controls}
			</div>
			{!showTree && <Sessions model={model} root={project?.workspace ?? root} filter={filter} projects={projects} />}
		</ToneScope>
	);
}

function Segment({ active, onClick, children }: { active: boolean; onClick: () => void; children: ReactNode }) {
	return (
		<ToneButton
			className={toneClass("segmented-item", styles.segment)}
			variant="ghost"
			size="sm"
			aria-pressed={active}
			data-pressed={active}
			onClick={onClick}
		>
			{children}
		</ToneButton>
	);
}

function Picker({
	projects,
	project,
	onChoose,
}: {
	projects: readonly SessionRow[];
	project: SessionRow | undefined;
	onChoose: (id?: WorkspaceId) => void;
}) {
	const popup = usePopup();
	const label = project?.name ?? "全部项目";
	return (
		<Menu.Root popup={popup}>
			<Menu.Trigger
				render={
					<button
						type="button"
						className={toneClass("select-trigger", styles.picker)}
						aria-label="按项目筛选会话"
						aria-description={label}
						title={label}
					/>
				}
			>
				<span className={styles.name}>{project?.name ?? "全部"}</span>
				<KeyboardArrowDownIcon aria-hidden="true" />
			</Menu.Trigger>
			<Menu.Portal>
				<Menu.Positioner sideOffset={4} align="end">
					<Menu.Popup className={toneClass("menu-content", styles.menu)} aria-label="按项目筛选会话">
						<Menu.Item
							className={toneClass("menu-item", styles.option)}
							aria-current={!project ? "true" : undefined}
							closeOnClick
							onClick={() => onChoose()}
						>
							全部项目
							{!project && <CheckIcon aria-hidden="true" />}
						</Menu.Item>
						<Menu.Separator />
						<div className={toneClass("select-content", styles.options)}>
							{projects.map((item) => (
								<Menu.Item
									key={item.workspace}
									className={toneClass("select-item", styles.option)}
									aria-current={item === project ? "true" : undefined}
									title={item.name}
									closeOnClick
									onClick={() => onChoose(item.workspace)}
								>
									<span className={styles.name}>{item.name}</span>
									{item === project && <CheckIcon aria-hidden="true" />}
								</Menu.Item>
							))}
						</div>
					</Menu.Popup>
				</Menu.Positioner>
			</Menu.Portal>
		</Menu.Root>
	);
}

function FilterMenu({ filter, setFilter }: { filter: Filter; setFilter: (filter: Filter) => void }) {
	const popup = usePopup();
	return (
		<Menu.Root popup={popup}>
			<Menu.Trigger
				render={
					<ToneButton
						className={styles.filter}
						variant="ghost"
						size="sm"
						data-rb-filter={filter}
						aria-label="筛选会话"
						aria-description={filters[filter]}
						title={filters[filter]}
					/>
				}
			>
				{filters[filter]}
				<KeyboardArrowDownIcon aria-hidden="true" />
			</Menu.Trigger>
			<Menu.Portal>
				<Menu.Positioner sideOffset={4} align="end">
					<Menu.Popup className={toneClass("menu-content", styles.menu)} aria-label="筛选会话">
						{(Object.keys(filters) as Filter[]).map((key) => (
							<Menu.Item
								key={key}
								className={toneClass("menu-item", styles.option)}
								aria-current={key === filter ? "true" : undefined}
								closeOnClick
								onClick={() => setFilter(key)}
							>
								{filters[key]}
								{key === filter && <CheckIcon aria-hidden="true" />}
							</Menu.Item>
						))}
					</Menu.Popup>
				</Menu.Positioner>
			</Menu.Portal>
		</Menu.Root>
	);
}

type SessionProps = SectionProps & { filter: Filter; projects: readonly SessionRow[] };

function Sessions({ root, model, filter, projects }: SessionProps) {
	const recent = useSelection(Recent, { workspace: root, screen: CodingApp });
	const rootName = model.source.useName(model.root);
	const action = useAction();
	const page = usePageView();
	const path = page.kind === "app" || page.kind === "target" ? page.path : [];
	const current = path.at(-1);
	const active =
		current?.present && current.kind === SessionWorkspace.name && path.some((part) => part.workspace === root)
			? current.workspace
			: undefined;
	const rows = recent.kind === "ready" ? recent.rows : [];
	// 当前会话可能早于第一页。只补读当前地址上有权限的父级。
	const parent = active && !rows.some((row) => row.row === active) ? path.at(-2)?.workspace : undefined;
	const level = model.source.useLevel(
		parent,
		path.slice(0, -1).map((row) => row.workspace),
	);
	const missing =
		parent && level.kind === "ready"
			? model.level(level.value).sessions.find((row) => row.workspace === active)
			: undefined;
	if (recent.kind !== "ready") return null;
	const sessions = rows.map(rowOf);
	if (missing?.kind === "workspace" && missing.presence.kind === "present") sessions.push(missing);
	if (!sessions.length && root === model.root && !recent.moreAfter) return null;
	const names = new Map(projects.map((project) => [project.workspace, project.name]));
	const visible = groupRows(
		sessions,
		filter,
		statusOf,
		(row) => row.workspace === active,
		(row) => {
			if (root !== model.root) return;
			const parent = row.path.at(-2);
			if (parent === model.root && rootName.kind === "ready") return { id: parent, name: rootName.value };
			const name = parent && names.get(parent);
			if (name) return { id: parent, name };
		},
	);
	return (
		<div data-rb-recent="" className={styles.list}>
			<SideNavigation.Root aria-label="会话">
				<SideNavigation.List>
					{visible.map(({ row, heading, project }) => (
						<SideNavigation.Item key={row.workspace} data-coding-item-of="session">
							{heading && <h3 className={styles.heading}>{heading}</h3>}
							{project && (
								<h4 className={styles.project} title={project}>
									{project}
								</h4>
							)}
							<SessionCell model={model} row={row} />
						</SideNavigation.Item>
					))}
				</SideNavigation.List>
			</SideNavigation.Root>
			{!visible.length && (
				<output className={styles.note}>{filter === "recent" ? "暂无会话" : "暂无匹配会话"}</output>
			)}
			{recent.moreAfter && (
				<ToneButton
					variant="ghost"
					size="sm"
					disabled={action.pending}
					onClick={() => action.run((ctx) => recent.more(ctx))}
				>
					加载更多
				</ToneButton>
			)}
			{action.error && (
				<span role="alert" className={styles.note}>
					{action.error}
				</span>
			)}
		</div>
	);
}

class Guard extends Component<{ children: ReactNode; fallback: ReactNode }, { failed: boolean }> {
	state = { failed: false };
	static getDerivedStateFromError() {
		return { failed: true };
	}
	render() {
		return this.state.failed ? this.props.fallback : this.props.children;
	}
}

function NativeRows({ bots, model }: ListProps) {
	const Row = useComponent(RailRowView);
	return Row ? bots.map((bot) => <Row key={bot.row} row={rowOf(bot)} model={model} />) : null;
}

function Contacts(props: ListProps) {
	return (
		<Guard fallback={<NativeRows {...props} />}>
			<ContactList {...props} />
		</Guard>
	);
}

function ContactList(props: ListProps) {
	const { bots, model, state } = props;
	const narrow = useNarrowViewport();
	const [open, setOpen] = useState(true);
	if (state === "loading" || (state === "ready" && bots.length === 0 && !narrow)) return null;
	return (
		<ToneScope className={styles.list} data-rb-contacts-list="">
			<ToneButton
				className={styles.heading}
				variant="ghost"
				size="sm"
				aria-expanded={open}
				onClick={() => setOpen(!open)}
			>
				BOT {state === "ready" && `· ${bots.length}`}
				<KeyboardArrowDownIcon aria-hidden="true" />
			</ToneButton>
			{!open ? null : state !== "ready" ? (
				<span className={styles.note}>{state === "failed" ? "读取 BOT 列表失败" : "无法读取 BOT 列表"}</span>
			) : bots.length === 0 ? (
				<span className={styles.note}>在会话菜单中选择「设为 BOT」</span>
			) : narrow ? (
				<NativeRows {...props} />
			) : (
				bots.map((bot) => <SessionCell key={bot.row} row={rowOf(bot)} bot model={model} />)
			)}
		</ToneScope>
	);
}
