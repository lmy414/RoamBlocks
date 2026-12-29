import { BACKGROUND_CONTEXT, MyMarks, type WorkspaceId } from "@earendil-works/pi-roam/v1";
import { useHost } from "@earendil-works/pi-roam/v1/web";
import { useState } from "react";
import { botNameKey, type Contact } from "./contacts.ts";
import { bot, Home, type Snapshot } from "./contract.ts";
import { ToneAlert, ToneButton, ToneCheckbox, ToneInput } from "./dist/tone.js";
import s from "./home.module.css";
import { Portrait } from "./portrait.tsx";

export function CreateBot({
	view,
	contacts,
	projects,
	done,
}: {
	view: Snapshot;
	contacts: Contact[];
	projects?: WorkspaceId[];
	done: (id?: WorkspaceId) => void;
}) {
	const host = useHost();
	// Keep the receipt key if Pi created the contact but MyMarks.set did not finish.
	const [request] = useState(() => crypto.randomUUID());
	const [name, setName] = useState("");
	const [note, setNote] = useState("");
	const [face, choose] = useState("0");
	const [grant, approve] = useState(false);
	const [busy, save] = useState(false);
	const [error, warn] = useState(false);
	const disabled = busy || !grant || !name.trim() || !note.trim() || !!view.installing || !!view.directory.invalid;
	async function create() {
		if (disabled || !projects) return;
		const key = botNameKey(name);
		if (contacts.some((c) => botNameKey(c.name) === key)) {
			warn(true);
			return;
		}
		save(true);
		warn(false);
		try {
			const id = await host.root(async (ctx) => {
				const remote = await ctx.get(Home, {});
				const workspace = (await remote.create(
					{ root: view.root, request, name, note, face, projects, folder: view.folder },
					ctx,
				)) as WorkspaceId;
				await (await ctx.get(MyMarks, {})).set({ workspace, row: workspace, mark: bot.name, value: true }, ctx);
				return workspace;
			}, BACKGROUND_CONTEXT);
			done(id);
		} catch {
			warn(true);
			save(false);
		}
	}
	return (
		<form
			className={s.newBot}
			onSubmit={(event) => {
				event.preventDefault();
				void create();
			}}
		>
			<fieldset disabled={busy}>
				<legend>头像</legend>
				<div className={s.faces}>
					{["0", "1", "2", "3", "4", "6"].map((id, i) => (
						<ToneButton
							key={id}
							variant="ghost"
							type="button"
							size="icon"
							aria-label={"头像 " + (i + 1)}
							aria-pressed={face === id}
							onClick={() => choose(id)}
						>
							<Portrait id={id} />
						</ToneButton>
					))}
				</div>
			</fieldset>
			<label htmlFor="rb-bot-0">
				名称
				<ToneInput
					id="rb-bot-0"
					placeholder="例如 RoamBlocks 工程 Bot"
					required
					maxLength={40}
					value={name}
					disabled={busy}
					onChange={(e) => setName(e.target.value)}
				/>
			</label>
			<label htmlFor="rb-bot-1">
				职责
				<ToneInput
					id="rb-bot-1"
					placeholder="维护工作台，核对改动"
					required
					maxLength={80}
					value={note}
					disabled={busy}
					onChange={(e) => setNote(e.target.value)}
				/>
			</label>
			<div>获准的项目文件夹</div>
			<ToneCheckbox
				checked={grant}
				disabled={busy}
				onCheckedChange={(v) => approve(v === true)}
				label={view.folder}
			/>
			<small>创建私人会话。交办时单独授权修改。</small>
			{error && <ToneAlert tone="destructive">创建未确认。请核对同名联系人和项目，资料未变可重试。</ToneAlert>}
			<div className={s.folderTitle}>
				<ToneButton variant="ghost" type="button" disabled={busy} onClick={() => done()}>
					取消
				</ToneButton>
				<ToneButton type="submit" disabled={disabled || !projects}>
					{busy ? "正在创建" : "创建 Bot"}
				</ToneButton>
			</div>
		</form>
	);
}
