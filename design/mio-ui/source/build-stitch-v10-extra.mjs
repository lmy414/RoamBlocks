import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const SCRATCH = path.dirname(fileURLToPath(import.meta.url));
const OUT = path.join(SCRATCH, "out");
fs.mkdirSync(OUT, { recursive: true });

const icons = JSON.parse(fs.readFileSync(path.join(SCRATCH, "kubai-line-icons.json"), "utf8"));

function compactPath(d) {
  return d.replace(/(-?\d+\.\d{2})\d+/g, "$1").replace(/\s+/g, " ").trim();
}

let usedIcons = new Set();
function icon(name, size = 16, cls = "", stroke = "") {
  if (!icons[name]) throw new Error(`Missing Kubai Line icon: ${name}`);
  usedIcons.add(name);
  const sw = stroke ? ` stroke-width="${stroke}"` : "";
  return `<svg class="k-icon${cls ? ` ${cls}` : ""}" width="${size}" height="${size}"${sw} viewBox="0 0 24 24" aria-hidden="true"><use href="#k-${name}"/></svg>`;
}

let usedAvatars = new Set();
const AVATAR_DEFS = {
  eng: `<symbol id="av-eng" viewBox="0 0 32 32"><rect width="32" height="32" rx="16" fill="#182730"/><rect x="8.5" y="10.5" width="15" height="13.5" rx="6.5" fill="#DCE8EE"/><path d="M12 9.2H20" stroke="#7FA8BA" stroke-width="2" stroke-linecap="round"/><rect x="10.2" y="13.3" width="5.2" height="4.4" rx="2.2" fill="#182730"/><rect x="16.6" y="13.3" width="5.2" height="4.4" rx="2.2" fill="#182730"/><path d="M15.4 15.5H16.6" stroke="#182730" stroke-width="1.5"/><circle cx="12.8" cy="15.5" r="1.05" fill="#89C2D9"/><circle cx="19.2" cy="15.5" r="1.05" fill="#89C2D9"/><path d="M14 20.1C15.1 20.9 16.9 20.9 18 20.1" stroke="#315263" stroke-width="1.5" stroke-linecap="round" fill="none"/></symbol>`,
  bot2: `<symbol id="av-bot2" viewBox="0 0 32 32"><rect width="32" height="32" rx="16" fill="#1D2A24"/><circle cx="16" cy="16.5" r="7.2" fill="#DCECE4"/><circle cx="13.2" cy="15.6" r="1.3" fill="#1D2A24"/><circle cx="18.8" cy="15.6" r="1.3" fill="#1D2A24"/><path d="M13.8 19.3C15 20.2 17 20.2 18.2 19.3" stroke="#2D5A46" stroke-width="1.5" stroke-linecap="round" fill="none"/><path d="M16 7.5V10.2" stroke="#68B894" stroke-width="1.8" stroke-linecap="round"/></symbol>`,
  bot3: `<symbol id="av-bot3" viewBox="0 0 32 32"><rect width="32" height="32" rx="16" fill="#2A241B"/><rect x="9" y="10.2" width="14" height="13.2" rx="5" fill="#EFE6D6"/><circle cx="13.2" cy="16.2" r="1.35" fill="#2A241B"/><circle cx="18.8" cy="16.2" r="1.35" fill="#2A241B"/><path d="M13.6 19.8H18.4" stroke="#9A7440" stroke-width="1.6" stroke-linecap="round"/></symbol>`,
};
function avatar(key, size = 24) {
  usedAvatars.add(key);
  return `<svg width="${size}" height="${size}" viewBox="0 0 32 32" aria-hidden="true" style="flex-shrink:0;border-radius:999px;display:block"><use href="#av-${key}"/></svg>`;
}
const avatarMio = (s = 24) => `<span class="mio-av" style="width:${s}px;height:${s}px" aria-hidden="true"></span>`;
const avatarEng = (s = 24) => avatar("eng", s);

const SHARED_CSS = `
:root {
  --bg-chrome: #0A0A0B;
  --bg-panel: #0D0D0E;
  --bg-canvas: #111113;
  --bg-well: #0C0C0E;
  --bg-elevated: #18181B;
  --bg-hover: rgba(255, 255, 255, 0.04);
  --bg-active: rgba(255, 255, 255, 0.065);
  --line: rgba(255, 255, 255, 0.06);
  --line-strong: rgba(255, 255, 255, 0.10);
  --ink: #F4F4F5;
  --ink-2: #A1A1AA;
  --ink-3: #71717A;
  --accent: #F4F4F5;
  --accent-ink: #0A0A0B;
  --dot-live: #60A5FA;
  --dot-ok: #52C48A;
  --dot-warn: #D9A441;
  --dot-err: #E06C75;
  --font: -apple-system, BlinkMacSystemFont, "Inter", "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif;
  --mono: "JetBrains Mono", "SFMono-Regular", ui-monospace, Menlo, Consolas, monospace;
}

* { box-sizing: border-box; margin: 0; padding: 0; }
.mio-av {
  display: inline-block;
  flex-shrink: 0;
  border-radius: 999px;
  background: #FFFFFF url("../../assets/mio-avatar.jpg") center/88% no-repeat;
  box-shadow: inset 0 0 0 1px rgba(17,19,24,0.08), 0 0 0 1px rgba(255,255,255,0.14);
}
html, body {
  width: 100%;
  height: 100%;
  background: var(--bg-chrome);
  color: var(--ink);
  font-family: var(--font);
  font-size: 13px;
  line-height: 1.5;
  overflow: hidden;
  -webkit-font-smoothing: antialiased;
}
button, input, select { font: inherit; color: inherit; background: none; border: none; outline: none; }
button { cursor: pointer; }
button:focus-visible, input:focus-visible, [tabindex]:focus-visible {
  outline: 1.5px solid rgba(244, 244, 245, 0.55);
  outline-offset: 2px;
}
.k-icon { display: block; flex-shrink: 0; fill: none; stroke: currentColor; stroke-width: 1.5; stroke-linecap: round; stroke-linejoin: round; }
.tnum { font-variant-numeric: tabular-nums; }
.trunc { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }

/* App Shell */
.app {
  position: relative;
  display: grid;
  grid-template-rows: 40px minmax(0, 1fr);
  width: 100%;
  height: min(100vh, 900px);
  background: var(--bg-chrome);
  overflow: hidden;
}

/* Top Chrome */
.topbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  height: 40px;
  border-bottom: 1px solid var(--line);
  background: var(--bg-chrome);
  padding: 0 10px 0 0;
  gap: 8px;
  min-width: 0;
}
.top-left {
  display: flex;
  align-items: center;
  gap: 4px;
  width: 288px;
  flex-shrink: 0;
  padding-left: 10px;
}
.brand-mark {
  display: flex;
  align-items: center;
  gap: 7px;
  padding: 0 6px;
  font-size: 13px;
  font-weight: 600;
  letter-spacing: -0.01em;
  color: var(--ink);
}
.icon-btn {
  width: 28px;
  height: 28px;
  border-radius: 6px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--ink-2);
  transition: background-color 140ms ease, color 140ms ease;
}
.icon-btn:hover { background: var(--bg-hover); color: var(--ink); }
.icon-btn.active { background: var(--bg-active); color: var(--ink); }
.tabs { display: flex; align-items: center; gap: 2px; flex: 1; min-width: 0; overflow: hidden; padding: 0 4px; }
.mio-home-tab {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 28px;
  padding: 0 10px 0 6px;
  border-radius: 6px;
  font-size: 12px;
  font-weight: 500;
  color: var(--ink-2);
  white-space: nowrap;
  flex-shrink: 0;
}
.mio-home-tab.active { background: var(--bg-elevated); color: var(--ink); }
.tab-sep { width: 1px; height: 16px; background: var(--line-strong); margin: 0 6px; flex-shrink: 0; }
.tab {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 28px;
  padding: 0 10px;
  border-radius: 6px;
  font-size: 12px;
  font-weight: 500;
  color: var(--ink-2);
  max-width: 200px;
  min-width: 0;
  white-space: nowrap;
}
.tab.active { background: var(--bg-elevated); color: var(--ink); }
.tab-close { opacity: 0.45; display: inline-flex; margin-left: 2px; }
.top-right { display: flex; align-items: center; gap: 4px; flex-shrink: 0; }
.win-dot { width: 26px; height: 24px; display: inline-flex; align-items: center; justify-content: center; color: var(--ink-3); font-size: 12px; }

/* Body Grids */
.body { display: grid; grid-template-columns: 48px 240px minmax(0, 1fr) 420px; min-height: 0; min-width: 0; overflow: hidden; }
.body.browser-wide { grid-template-columns: 48px 240px minmax(0, 1fr) 460px; }
.body.detail-mode { grid-template-columns: 48px 240px minmax(0, 1fr) 360px; }
.body.focus-mode { grid-template-columns: 48px 240px minmax(0, 1fr); }
.body.settings-mode { grid-template-columns: 48px 220px minmax(0, 1fr); }
.body.sched-mode { grid-template-columns: 48px 220px minmax(0, 1fr) 360px; }
.body.update-mode { grid-template-columns: 48px 220px minmax(0, 1fr) 380px; }

/* Rail */
.rail {
  background: var(--bg-chrome);
  border-right: 1px solid var(--line);
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: space-between;
  padding: 10px 0 12px;
}
.rail-group { display: flex; flex-direction: column; align-items: center; gap: 4px; }
.rail-btn {
  position: relative;
  width: 34px;
  height: 34px;
  border-radius: 8px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--ink-3);
}
.rail-btn.active { background: var(--bg-active); color: var(--ink); }
.rail-dot { position: absolute; top: 7px; right: 7px; width: 5px; height: 5px; border-radius: 999px; background: var(--dot-live); }
.owner-avatar {
  width: 26px;
  height: 26px;
  border-radius: 999px;
  background: #27272A;
  color: var(--ink);
  font-size: 12px;
  font-weight: 600;
  display: flex;
  align-items: center;
  justify-content: center;
  margin-top: 6px;
}

/* Sidebar (2-level hierarchy: Bot -> 统筹 -> indented workers) */
.sidebar { background: var(--bg-panel); border-right: 1px solid var(--line); display: flex; flex-direction: column; min-height: 0; min-width: 0; }
.search-box {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 10px 10px 8px;
  height: 32px;
  padding: 0 10px;
  border-radius: 7px;
  background: rgba(255, 255, 255, 0.035);
  color: var(--ink-3);
  font-size: 12px;
}
.search-box kbd { margin-left: auto; font-family: var(--font); font-size: 12px; color: var(--ink-3); opacity: 0.7; }
.mio-zone { padding: 2px 6px 10px; border-bottom: 1px solid var(--line); margin-bottom: 4px; flex-shrink: 0; }
.mio-entry { width: 100%; display: flex; align-items: center; gap: 9px; padding: 8px; border-radius: 7px; color: var(--ink-2); text-align: left; }
.mio-entry.active { background: var(--bg-active); color: var(--ink); }
.bots-zone { flex: 1; min-height: 0; display: flex; flex-direction: column; }
.sec-head { display: flex; align-items: center; justify-content: space-between; padding: 8px 12px 4px; font-size: 12px; font-weight: 500; color: var(--ink-3); }
.bot-list { flex: 1; min-height: 0; overflow-y: auto; padding: 2px 6px; }
.bot-row { display: flex; align-items: center; gap: 9px; padding: 7px 8px; border-radius: 7px; color: var(--ink-2); }
.bot-row.active { background: var(--bg-active); color: var(--ink); }
.bot-row.active-parent { color: var(--ink); }
.bot-meta { flex: 1; min-width: 0; }
.bot-name-line { display: flex; align-items: center; justify-content: space-between; gap: 6px; }
.bot-name { font-size: 13px; font-weight: 500; color: var(--ink); }
.bot-time { font-size: 12px; color: var(--ink-3); flex-shrink: 0; }
.bot-sub { font-size: 12px; color: var(--ink-3); margin-top: 1px; }
.sub-sessions { margin: 2px 0 6px 18px; padding-left: 9px; border-left: 1px solid var(--line); display: flex; flex-direction: column; gap: 1px; }
.sub-workers { margin: 1px 0 4px 12px; padding-left: 9px; border-left: 1px solid var(--line); display: flex; flex-direction: column; gap: 1px; }
.sub-row { display: flex; align-items: center; gap: 7px; height: 30px; padding: 0 8px; border-radius: 6px; font-size: 12px; color: var(--ink-2); min-width: 0; width: 100%; text-align: left; }
.sub-row.active { background: var(--bg-active); color: var(--ink); font-weight: 500; }
.sdot { width: 5px; height: 5px; border-radius: 999px; flex-shrink: 0; background: var(--ink-3); }
.sdot.live { background: var(--dot-live); }
.sdot.ok { background: var(--dot-ok); }
.sdot.warn { background: var(--dot-warn); }
.sdot.err { background: var(--dot-err); }
.sidebar-foot { border-top: 1px solid var(--line); padding: 8px 10px; }
.foot-btn { width: 100%; height: 32px; padding: 0 8px; border-radius: 6px; display: flex; align-items: center; gap: 7px; font-size: 12px; color: var(--ink-2); }

/* Right-click Context Menu (Screen 12) */
.ctx-menu {
  position: absolute;
  left: 218px;
  top: 204px;
  width: 196px;
  padding: 5px;
  border-radius: 10px;
  background: #18181B;
  border: 1px solid var(--line-strong);
  box-shadow: 0 18px 44px rgba(0, 0, 0, 0.56);
  display: flex;
  flex-direction: column;
  gap: 1px;
  z-index: 25;
}
.ctx-item {
  width: 100%;
  height: 32px;
  padding: 0 10px;
  border-radius: 6px;
  display: flex;
  align-items: center;
  gap: 9px;
  font-size: 12px;
  color: var(--ink-2);
  text-align: left;
}
.ctx-item:hover { background: var(--bg-hover); color: var(--ink); }
.ctx-item.active { background: var(--bg-active); color: var(--ink); font-weight: 500; }
.ctx-item.danger { color: #E5A0A0; }
.ctx-sep { height: 1px; background: var(--line); margin: 4px 6px; }

/* Center Chat Canvas */
.canvas { background: var(--bg-canvas); display: flex; flex-direction: column; min-height: 0; min-width: 0; position: relative; }
.ctx-strip { display: flex; align-items: center; justify-content: space-between; height: 36px; padding: 0 24px; border-bottom: 1px solid var(--line); font-size: 12px; color: var(--ink-2); flex-shrink: 0; }
.ctx-strip-left { display: flex; align-items: center; gap: 8px; min-width: 0; }
.ctx-link { display: inline-flex; align-items: center; gap: 4px; color: var(--ink-2); }
.chat-scroll { flex: 1; min-height: 0; overflow-y: auto; padding: 20px 28px 12px; display: flex; flex-direction: column; gap: 18px; }
.chat-col { width: 100%; max-width: 680px; margin: 0 auto; display: flex; flex-direction: column; gap: 18px; }
.msg-user-wrap { display: flex; justify-content: flex-end; }
.msg-user { max-width: 78%; background: var(--bg-elevated); color: var(--ink); padding: 10px 14px; border-radius: 12px; font-size: 13px; line-height: 1.55; }
.msg-bot { display: flex; flex-direction: column; gap: 10px; }
.msg-head { display: flex; align-items: center; gap: 8px; font-size: 12px; color: var(--ink-3); }
.msg-head strong { font-weight: 500; color: var(--ink); font-size: 13px; }
.msg-body { padding-left: 32px; display: flex; flex-direction: column; gap: 10px; }
.prose { font-size: 13px; line-height: 1.65; color: #E4E4E7; }
.prose code { font-family: var(--mono); font-size: 12px; background: rgba(255,255,255,0.06); padding: 1px 5px; border-radius: 4px; color: var(--ink); }
.tool-row { display: flex; align-items: center; gap: 8px; min-height: 30px; padding: 4px 8px; border-radius: 6px; color: var(--ink-2); font-size: 12px; width: 100%; text-align: left; }
.tool-cmd { font-family: var(--mono); font-size: 12px; color: var(--ink-2); }
.tool-meta { margin-left: auto; color: var(--ink-3); font-size: 12px; display: inline-flex; align-items: center; gap: 6px; flex-shrink: 0; }
.tool-block { border-radius: 8px; background: var(--bg-well); border: 1px solid var(--line); overflow: hidden; }
.tool-block-head { display: flex; align-items: center; gap: 8px; height: 34px; padding: 0 12px; border-bottom: 1px solid var(--line); font-size: 12px; color: var(--ink-2); }
.tool-block-cmd { font-family: var(--mono); font-size: 12px; color: var(--ink); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.tool-out { font-family: var(--mono); font-size: 12px; line-height: 1.65; padding: 10px 12px; color: var(--ink-2); white-space: pre; overflow-x: auto; }
.fold-mask { position: relative; overflow: hidden; -webkit-mask-image: linear-gradient(to bottom, #000 calc(100% - 72px), transparent 100%); mask-image: linear-gradient(to bottom, #000 calc(100% - 72px), transparent 100%); }
.fold-btn { display: flex; align-items: center; justify-content: center; gap: 6px; width: 100%; height: 34px; font-size: 12px; font-weight: 500; color: var(--ink-2); border-top: 1px solid var(--line); }
.fold-btn-plain { display: inline-flex; align-items: center; gap: 5px; padding: 4px 0; font-size: 12px; font-weight: 500; color: var(--ink-2); width: fit-content; }
.msg-actions { display: flex; align-items: center; gap: 4px; color: var(--ink-3); margin-top: 2px; }

/* Composer & Toast */
.composer-dock { padding: 8px 28px 16px; display: flex; flex-direction: column; align-items: center; gap: 8px; flex-shrink: 0; }
.composer { width: 100%; max-width: 680px; background: var(--bg-elevated); border: 1px solid var(--line-strong); border-radius: 12px; padding: 12px 12px 8px; display: flex; flex-direction: column; gap: 12px; }
.composer-input { width: 100%; min-height: 24px; font-size: 13px; color: var(--ink-3); padding: 0 4px; }
.composer-bar { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.composer-tools { display: flex; align-items: center; gap: 4px; }
.pill-select { display: inline-flex; align-items: center; gap: 4px; height: 28px; padding: 0 8px; border-radius: 6px; font-size: 12px; color: var(--ink-2); }
.ctx-ring { display: inline-flex; align-items: center; gap: 5px; font-size: 12px; color: var(--ink-3); padding: 0 6px; }
.send-btn { width: 28px; height: 28px; border-radius: 999px; background: var(--accent); color: var(--accent-ink); display: inline-flex; align-items: center; justify-content: center; }
.undo-toast { width: 100%; max-width: 720px; display: flex; align-items: center; justify-content: space-between; gap: 12px; height: 36px; padding: 0 12px; border-radius: 8px; background: var(--bg-elevated); border: 1px solid var(--line-strong); font-size: 12px; color: var(--ink); }
.undo-btn { display: inline-flex; align-items: center; gap: 5px; height: 24px; padding: 0 9px; border-radius: 5px; font-size: 12px; font-weight: 500; color: var(--ink); background: rgba(255,255,255,0.08); }

/* Right Panel */
.rpanel { background: var(--bg-panel); border-left: 1px solid var(--line); display: flex; flex-direction: column; min-height: 0; min-width: 0; }
.rp-head { display: flex; align-items: center; justify-content: space-between; height: 44px; padding: 0 12px; border-bottom: 1px solid var(--line); gap: 6px; flex-shrink: 0; }
.rp-tabs { display: flex; align-items: center; gap: 2px; min-width: 0; }
.rp-tab { display: inline-flex; align-items: center; gap: 5px; height: 28px; padding: 0 8px; border-radius: 6px; font-size: 12px; font-weight: 500; color: var(--ink-3); white-space: nowrap; }
.rp-tab.active { background: var(--bg-active); color: var(--ink); }
.rp-body { flex: 1; min-height: 0; overflow-y: auto; padding: 16px 18px; display: flex; flex-direction: column; gap: 16px; }
.rp-foot { border-top: 1px solid var(--line); padding: 10px 14px; flex-shrink: 0; }
.br-status-bar { height: 32px; padding: 0 12px; border-top: 1px solid var(--line); display: flex; align-items: center; justify-content: space-between; font-size: 12px; color: var(--ink-3); flex-shrink: 0; }
.kbd-chip { display: inline-flex; align-items: center; gap: 5px; color: var(--ink-2); font-size: 12px; }

/* Segmented, Buttons, Switch, Pager */
.seg { display: inline-flex; padding: 2px; border-radius: 7px; background: rgba(255,255,255,0.04); }
.seg-btn { height: 24px; padding: 0 10px; border-radius: 5px; font-size: 12px; font-weight: 500; color: var(--ink-3); white-space: nowrap; }
.seg-btn.active { background: var(--bg-elevated); color: var(--ink); }
.btn-sec { height: 28px; padding: 0 10px; border-radius: 6px; font-size: 12px; color: var(--ink-2); background: rgba(255,255,255,0.06); display: inline-flex; align-items: center; gap: 5px; white-space: nowrap; }
.btn-pri { height: 28px; padding: 0 12px; border-radius: 6px; font-size: 12px; font-weight: 500; background: var(--ink); color: var(--bg-chrome); display: inline-flex; align-items: center; gap: 5px; white-space: nowrap; }
.btn-ghost { height: 26px; padding: 0 8px; border-radius: 6px; font-size: 12px; color: var(--ink-2); display: inline-flex; align-items: center; gap: 5px; white-space: nowrap; }
.switch { width: 34px; height: 20px; border-radius: 999px; background: var(--ink); padding: 2px; display: flex; justify-content: flex-end; align-items: center; flex-shrink: 0; }
.switch::after { content: ""; width: 16px; height: 16px; border-radius: 999px; background: var(--bg-chrome); }
.switch.off { background: rgba(255,255,255,0.14); justify-content: flex-start; }
.pager { height: 42px; border-top: 1px solid var(--line); background: var(--bg-panel); padding: 0 28px; display: flex; align-items: center; justify-content: space-between; gap: 8px; flex-shrink: 0; }
.pager-info { font-size: 12px; color: var(--ink-3); }
.pager-slots { display: flex; align-items: center; gap: 2px; }
.pg-btn { width: 26px; height: 26px; border-radius: 6px; display: inline-flex; align-items: center; justify-content: center; font-size: 12px; color: var(--ink-2); font-variant-numeric: tabular-nums; }
.pg-btn.current { background: var(--ink); color: var(--bg-chrome); font-weight: 600; }
.pg-btn:disabled { opacity: 0.3; cursor: default; }

/* Settings & Management Pages */
.settings-nav { background: var(--bg-panel); border-right: 1px solid var(--line); padding: 16px 10px; display: flex; flex-direction: column; gap: 20px; overflow-y: auto; }
.sn-group { display: flex; flex-direction: column; gap: 2px; }
.sn-label { padding: 0 10px 4px; font-size: 12px; font-weight: 500; color: var(--ink-3); }
.sn-item { display: flex; align-items: center; gap: 8px; height: 32px; padding: 0 10px; border-radius: 6px; font-size: 13px; color: var(--ink-2); text-align: left; }
.sn-item.active { background: var(--bg-active); color: var(--ink); font-weight: 500; }
.sn-cnt { margin-left: auto; font-size: 12px; color: var(--ink-3); }
.settings-main { background: var(--bg-canvas); overflow-y: auto; padding: 32px 40px 48px; min-height: 0; }
.settings-inner { max-width: 720px; margin: 0 auto; display: flex; flex-direction: column; gap: 24px; }
.st-head { display: flex; align-items: flex-end; justify-content: space-between; gap: 16px; padding-bottom: 16px; border-bottom: 1px solid var(--line); }
.st-title { font-size: 19px; font-weight: 600; letter-spacing: -0.02em; color: var(--ink); }
.st-sub { font-size: 12px; color: var(--ink-3); margin-top: 4px; }
.st-sec-title { font-size: 12px; font-weight: 500; color: var(--ink-3); padding-bottom: 8px; border-bottom: 1px solid var(--line); }
.st-rows { display: flex; flex-direction: column; }
.st-row { display: flex; align-items: center; justify-content: space-between; gap: 20px; padding: 15px 0; border-bottom: 1px solid var(--line); }
.st-row-left { min-width: 0; flex: 1; }
.st-row-title { font-size: 13px; font-weight: 500; color: var(--ink); display: flex; align-items: center; gap: 8px; }
.st-row-desc { font-size: 12px; color: var(--ink-3); margin-top: 3px; }
.st-controls { display: flex; align-items: center; gap: 8px; flex-shrink: 0; }
.st-select { display: inline-flex; align-items: center; justify-content: space-between; gap: 10px; height: 32px; padding: 0 10px; border-radius: 7px; background: var(--bg-elevated); border: 1px solid var(--line-strong); font-size: 12px; color: var(--ink); min-width: 136px; }
.st-select.sm { min-width: 78px; }
.st-input { height: 32px; padding: 0 10px; border-radius: 7px; background: var(--bg-elevated); border: 1px solid var(--line-strong); font-size: 12px; color: var(--ink); width: 220px; display: inline-flex; align-items: center; }

.page-main { background: var(--bg-canvas); display: flex; flex-direction: column; min-height: 0; min-width: 0; }
.page-head { display: flex; align-items: center; justify-content: space-between; gap: 16px; padding: 18px 28px 14px; border-bottom: 1px solid var(--line); flex-shrink: 0; }
.page-title-wrap { display: flex; align-items: baseline; gap: 10px; min-width: 0; }
.page-title { font-size: 17px; font-weight: 600; letter-spacing: -0.02em; color: var(--ink); }
.page-count { font-size: 12px; color: var(--ink-3); }
.page-actions { display: flex; align-items: center; gap: 8px; flex-shrink: 0; }
.page-scroll { flex: 1; min-height: 0; overflow-y: auto; padding: 20px 28px 24px; }
.doc-wrap { max-width: 720px; margin: 0 auto; display: flex; flex-direction: column; gap: 20px; }

/* Screen 10: Files & Diff */
.wt-bar { display: flex; align-items: center; justify-content: space-between; gap: 8px; height: 40px; padding: 0 12px; border-bottom: 1px solid var(--line); flex-shrink: 0; }
.wt-branch { display: inline-flex; align-items: center; gap: 6px; font-size: 12px; font-weight: 500; color: var(--ink); min-width: 0; }
.file-list { border-bottom: 1px solid var(--line); flex-shrink: 0; }
.file-row { display: flex; align-items: center; gap: 8px; height: 34px; padding: 0 12px; font-size: 12px; color: var(--ink-2); width: 100%; text-align: left; border-bottom: 1px solid var(--line); }
.file-row:last-child { border-bottom: none; }
.file-row.active { background: var(--bg-active); color: var(--ink); font-weight: 500; }
.file-stat { margin-left: auto; display: inline-flex; gap: 6px; font-family: var(--mono); font-size: 12px; flex-shrink: 0; }
.stat-add { color: #52C48A; }
.stat-del { color: #E06C75; }
.diff-pane { flex: 1; min-height: 0; display: flex; flex-direction: column; background: var(--bg-well); }
.diff-head { display: flex; align-items: center; justify-content: space-between; height: 34px; padding: 0 12px; border-bottom: 1px solid var(--line); font-family: var(--mono); font-size: 12px; color: var(--ink-2); flex-shrink: 0; }
.diff-body { flex: 1; min-height: 0; overflow: auto; padding: 8px 0; font-family: var(--mono); font-size: 12px; line-height: 1.65; }
.dl { display: block; padding: 0 12px; white-space: pre; }
.dl-hunk { color: #60A5FA; padding-top: 4px; }
.dl-ctx { color: var(--ink-3); }
.dl-del { background: rgba(224, 108, 117, 0.09); color: #E5A0A0; }
.dl-add { background: rgba(82, 196, 138, 0.09); color: #9EDBB9; }

/* Screen 11: Task Detail */
.kv-table { display: flex; flex-direction: column; gap: 10px; padding: 14px 0; border-top: 1px solid var(--line); border-bottom: 1px solid var(--line); }
.kv-row { display: grid; grid-template-columns: 82px minmax(0, 1fr); gap: 12px; align-items: center; font-size: 12px; }
.kv-k { color: var(--ink-3); }
.kv-v { color: var(--ink-2); display: inline-flex; align-items: center; gap: 6px; min-width: 0; }
.check-list { display: flex; flex-direction: column; }
.check-row { display: flex; align-items: center; gap: 9px; padding: 9px 0; border-bottom: 1px solid var(--line); font-size: 13px; color: var(--ink); }
.check-box { width: 16px; height: 16px; border-radius: 4px; border: 1px solid var(--line-strong); display: inline-flex; align-items: center; justify-content: center; flex-shrink: 0; color: var(--dot-ok); }
.check-box.done { background: rgba(82,196,138,0.12); border-color: rgba(82,196,138,0.35); }
.tl-list { display: flex; flex-direction: column; gap: 14px; }
.tl-item { display: flex; gap: 10px; align-items: flex-start; }
.tl-main { flex: 1; min-width: 0; }
.tl-meta { display: flex; align-items: center; justify-content: space-between; gap: 8px; font-size: 12px; color: var(--ink-3); }
.tl-meta strong { color: var(--ink); font-weight: 500; }
.tl-text { font-size: 12px; color: var(--ink-2); margin-top: 2px; line-height: 1.55; }
.note-input { display: flex; align-items: center; gap: 8px; height: 36px; padding: 0 10px; border-radius: 8px; background: var(--bg-elevated); border: 1px solid var(--line); font-size: 12px; color: var(--ink-3); }

/* Screen 12: Avatar Picker */
.av-picker { display: flex; align-items: center; gap: 10px; }
.av-opt { width: 40px; height: 40px; border-radius: 999px; padding: 2px; border: 1.5px solid transparent; display: inline-flex; align-items: center; justify-content: center; }
.av-opt.selected { border-color: var(--ink); }

/* Screen 13: Memory Center */
.mem-row { display: flex; align-items: flex-start; justify-content: space-between; gap: 16px; padding: 14px 0; border-bottom: 1px solid var(--line); }
.mem-row.selected { background: rgba(255,255,255,0.03); margin: 0 -10px; padding: 14px 10px; border-radius: 8px; border-bottom-color: transparent; }
.mem-main { min-width: 0; flex: 1; display: flex; flex-direction: column; gap: 4px; }
.mem-title { font-size: 13px; font-weight: 500; color: var(--ink); display: flex; align-items: center; gap: 8px; }
.mem-desc { font-size: 12px; color: var(--ink-2); line-height: 1.5; }
.mem-meta { font-size: 12px; color: var(--ink-3); display: flex; align-items: center; gap: 8px; margin-top: 2px; }
.tag-pill { display: inline-flex; align-items: center; height: 20px; padding: 0 7px; border-radius: 4px; background: rgba(255,255,255,0.05); font-size: 12px; color: var(--ink-2); }
.well-edit { border-radius: 8px; background: var(--bg-well); border: 1px solid var(--line); padding: 12px; font-size: 12px; line-height: 1.6; color: var(--ink); }

/* Screen 14: Updates & Pop Confirm */
.snap-row { position: relative; display: flex; align-items: center; justify-content: space-between; gap: 16px; padding: 14px 0; border-bottom: 1px solid var(--line); }
.pop-confirm {
  position: absolute;
  right: 0;
  top: 46px;
  z-index: 15;
  width: 276px;
  padding: 14px;
  border-radius: 10px;
  background: #1C1C20;
  border: 1px solid var(--line-strong);
  box-shadow: 0 14px 36px rgba(0,0,0,0.52);
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.pop-title { font-size: 13px; font-weight: 500; color: var(--ink); }
.pop-desc { font-size: 12px; color: var(--ink-3); line-height: 1.5; }
.pop-actions { display: flex; justify-content: flex-end; gap: 6px; margin-top: 4px; }
.ap-item { padding: 14px 0; border-bottom: 1px solid var(--line); display: flex; flex-direction: column; gap: 8px; }
.ap-item-head { display: flex; align-items: center; justify-content: space-between; gap: 8px; font-size: 13px; font-weight: 500; color: var(--ink); }
.ap-item-desc { font-size: 12px; color: var(--ink-3); line-height: 1.5; }
.ap-item-foot { display: flex; align-items: center; justify-content: space-between; gap: 8px; margin-top: 2px; }

/* Screen 15: Hairline Budget Bar */
.meter-track { width: 100%; height: 4px; border-radius: 999px; background: rgba(255,255,255,0.08); overflow: hidden; margin-top: 10px; }
.meter-fill { height: 100%; border-radius: 999px; background: var(--ink); }

/* Screen 17: Offline Strip & Empty State */
.offline-strip { display: flex; align-items: center; justify-content: space-between; gap: 12px; height: 38px; padding: 0 20px; background: rgba(217, 164, 65, 0.08); border-bottom: 1px solid rgba(217, 164, 65, 0.20); font-size: 12px; color: var(--ink); flex-shrink: 0; }
.err-foot { display: flex; align-items: center; justify-content: space-between; gap: 10px; padding: 8px 12px; border-top: 1px solid var(--line); background: rgba(224, 108, 117, 0.06); font-size: 12px; color: #E5A0A0; }
.hist-tools { padding: 12px 14px 10px; display: flex; flex-direction: column; gap: 10px; border-bottom: 1px solid var(--line); flex-shrink: 0; }
.hist-search { display: flex; align-items: center; gap: 8px; height: 32px; padding: 0 10px; border-radius: 7px; background: rgba(255,255,255,0.04); color: var(--ink); font-size: 12px; }
.empty-box { flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 10px; padding: 28px 24px; text-align: center; color: var(--ink-3); }
.empty-title { font-size: 13px; font-weight: 500; color: var(--ink); }
.empty-desc { font-size: 12px; color: var(--ink-3); max-width: 240px; line-height: 1.55; }
.onboard-strip { padding: 12px 14px; border-top: 1px solid var(--line); background: rgba(255,255,255,0.02); display: flex; align-items: center; justify-content: space-between; gap: 10px; font-size: 12px; color: var(--ink-2); flex-shrink: 0; }

/* Screen 18: Mobile 390px Responsive Kit */
.kit-stage { display: flex; align-items: center; justify-content: center; gap: 36px; padding: 16px 24px; height: 100%; background: var(--bg-chrome); overflow: hidden; }
.phone-col { display: flex; flex-direction: column; align-items: center; gap: 8px; }
.phone-label { font-size: 12px; color: var(--ink-3); display: inline-flex; align-items: center; gap: 6px; }
.phone {
  position: relative;
  width: 390px;
  height: 796px;
  border-radius: 18px;
  border: 1px solid var(--line-strong);
  background: var(--bg-canvas);
  overflow: hidden;
  display: flex;
  flex-direction: column;
  flex-shrink: 0;
}
.m-top { display: flex; align-items: center; justify-content: space-between; height: 48px; padding: 0 6px; border-bottom: 1px solid var(--line); background: var(--bg-chrome); flex-shrink: 0; }
.m-touch { min-width: 44px; min-height: 44px; border-radius: 8px; display: inline-flex; align-items: center; justify-content: center; color: var(--ink-2); }
.m-title { display: inline-flex; align-items: center; gap: 7px; font-size: 14px; font-weight: 600; color: var(--ink); }
.m-body { flex: 1; min-height: 0; overflow: hidden; padding: 14px 14px 10px; display: flex; flex-direction: column; gap: 14px; }
.m-composer { padding: 8px 12px 12px; border-top: 1px solid var(--line); background: var(--bg-chrome); display: flex; flex-direction: column; gap: 8px; flex-shrink: 0; }
.m-input-row { display: flex; align-items: center; gap: 8px; min-height: 44px; padding: 0 4px 0 12px; border-radius: 12px; background: var(--bg-elevated); border: 1px solid var(--line-strong); }
.m-input-ph { flex: 1; font-size: 16px; color: var(--ink-3); }
.m-send { width: 36px; height: 36px; border-radius: 999px; background: var(--ink); color: var(--bg-chrome); display: inline-flex; align-items: center; justify-content: center; margin: 4px; }
.m-drawer-scrim { position: absolute; inset: 0; background: rgba(0,0,0,0.58); display: flex; }
.m-drawer { width: 304px; height: 100%; background: var(--bg-panel); border-right: 1px solid var(--line-strong); display: flex; flex-direction: column; }
.m-nav-bar { display: grid; grid-template-columns: repeat(5, 1fr); height: 52px; border-top: 1px solid var(--line); background: var(--bg-chrome); flex-shrink: 0; }
.m-nav-item { min-height: 44px; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 2px; font-size: 12px; color: var(--ink-3); }
.m-nav-item.active { color: var(--ink); }
.m-action-bar { display: flex; align-items: center; gap: 8px; padding: 8px 14px 12px; border-top: 1px solid var(--line); background: var(--bg-chrome); flex-shrink: 0; }
.m-btn-sec { flex: 1; min-height: 44px; border-radius: 8px; background: rgba(255,255,255,0.06); color: var(--ink); font-size: 13px; font-weight: 500; display: inline-flex; align-items: center; justify-content: center; }
.m-btn-pri { flex: 1; min-height: 44px; border-radius: 8px; background: var(--ink); color: var(--bg-chrome); font-size: 13px; font-weight: 500; display: inline-flex; align-items: center; justify-content: center; }

/* Semantic Execution Motion & Tactile Micro-interactions (GPU-only, <=220ms hover/press) */
@keyframes mio-spin { to { transform: rotate(360deg); } }
@keyframes mio-beacon { 0% { transform: scale(1); opacity: 0.65; } 75%, 100% { transform: scale(2.5); opacity: 0; } }
@keyframes mio-breathe { 0%, 100% { opacity: 0.95; transform: scale(1); } 50% { opacity: 0.45; transform: scale(0.82); } }
@keyframes mio-shimmer { 0% { background-position: 120% 0; } 100% { background-position: -80% 0; } }
@keyframes mio-eq { 0%, 100% { transform: scaleY(0.32); } 50% { transform: scaleY(1); } }
@keyframes mio-blink { 0%, 49% { opacity: 1; } 50%, 100% { opacity: 0; } }
@keyframes mio-pop-in { from { opacity: 0; transform: translateY(-4px) scale(0.98); } to { opacity: 1; transform: none; } }
@keyframes mio-toast-in { from { opacity: 0; transform: translateY(8px); } to { opacity: 1; transform: none; } }

.spin-ring { width: 11px; height: 11px; border-radius: 999px; border: 1.5px solid rgba(96,165,250,0.28); border-top-color: var(--dot-live); animation: mio-spin 0.9s linear infinite; flex-shrink: 0; display: inline-block; }
.beacon { position: relative; width: 6px; height: 6px; border-radius: 999px; background: var(--dot-live); flex-shrink: 0; display: inline-block; }
.beacon::after { content: ""; position: absolute; inset: 0; border-radius: 999px; background: inherit; animation: mio-beacon 1.8s cubic-bezier(0,0.2,0.4,1) infinite; }
.beacon.ok { background: var(--dot-ok); }
.beacon-warn { width: 6px; height: 6px; border-radius: 999px; background: var(--dot-warn); animation: mio-breathe 2.2s ease-in-out infinite; flex-shrink: 0; display: inline-block; }
.live-shimmer { background: linear-gradient(90deg, var(--ink-2) 0%, var(--ink) 45%, var(--ink-2) 90%); background-size: 220% 100%; -webkit-background-clip: text; background-clip: text; color: transparent; animation: mio-shimmer 2.4s linear infinite; }
.bar-eq { display: inline-flex; align-items: center; gap: 2px; height: 12px; flex-shrink: 0; }
.bar-eq i { width: 2px; height: 100%; border-radius: 2px; background: var(--dot-live); transform-origin: center; animation: mio-eq 1.1s ease-in-out infinite; display: block; }
.bar-eq i:nth-child(2) { animation-delay: -0.35s; }
.bar-eq i:nth-child(3) { animation-delay: -0.7s; }
.ctx-menu, .pop-confirm { animation: mio-pop-in 160ms cubic-bezier(0.16,1,0.3,1) both; }
.undo-toast { animation: mio-toast-in 200ms cubic-bezier(0.16,1,0.3,1) both; }
.btn-pri, .btn-sec, .btn-ghost, .icon-btn, .rail-btn, .tab, .sub-row, .bot-row, .mio-entry, .send-btn, .pg-btn, .rp-tab, .seg-btn, .ctx-item, .fold-btn, .pill-select, .m-btn-pri, .m-btn-sec, .m-touch { transition: background-color 140ms ease, color 140ms ease, border-color 140ms ease, transform 100ms ease, opacity 140ms ease; }
.btn-pri:active, .btn-sec:active, .icon-btn:active, .send-btn:active, .pg-btn:active, .m-btn-pri:active, .m-btn-sec:active, .m-touch:active { transform: scale(0.96); }
.switch { transition: background-color 180ms cubic-bezier(0.2,0,0,1); }
.switch::after { transition: transform 180ms cubic-bezier(0.2,0,0,1); }

@media (prefers-reduced-motion: reduce) {
  *, *::before, *::after { animation: none !important; transition: none !important; }
  .live-shimmer { background: none; -webkit-background-clip: initial; background-clip: initial; color: var(--ink-2); }
}
`;

function renderRail(active = "chat") {
  return `<nav class="rail" aria-label="全局导航">
    <div class="rail-group">
      <button class="rail-btn ${active === "chat" ? "active" : ""}" title="对话" aria-label="对话">${icon("message-square", 17)}</button>
      <button class="rail-btn ${active === "board" ? "active" : ""}" title="看板" aria-label="看板">${icon("kanban", 17)}</button>
      <button class="rail-btn ${active === "schedule" ? "active" : ""}" title="定时" aria-label="定时">${icon("clock", 17)}</button>
      <button class="rail-btn ${active === "memory" ? "active" : ""}" title="记忆" aria-label="记忆">${icon("brain", 17)}</button>
    </div>
    <div class="rail-group">
      <button class="rail-btn ${active === "update" ? "active" : ""}" title="版本更新" aria-label="版本更新">${icon("download", 17)}<span class="rail-dot" aria-hidden="true"></span></button>
      <button class="rail-btn ${active === "settings" ? "active" : ""}" title="设置" aria-label="设置">${icon("settings", 17)}</button>
      <div class="owner-avatar" title="站长">M</div>
    </div>
  </nav>`;
}

function renderTopbarChat(activeTab = "mio", rightOpen = true) {
  return `<header class="topbar">
    <div class="top-left">
      <button class="icon-btn" title="收起侧栏" aria-label="收起侧栏">${icon("sidebar", 16)}</button>
      <div class="brand-mark">${avatarMio(18)}<span>Mio</span></div>
      <div style="margin-left:auto;display:flex;gap:2px">
        <button class="icon-btn" aria-label="后退">${icon("arrow-left", 15)}</button>
        <button class="icon-btn" aria-label="前进">${icon("arrow-right", 15)}</button>
      </div>
    </div>
    <button class="mio-home-tab ${activeTab === "mio" ? "active" : ""}" aria-current="${activeTab === "mio" ? "page" : "false"}">
      ${avatarMio(16)}<span>Mio</span>
    </button>
    <span class="tab-sep" aria-hidden="true"></span>
    <div class="tabs" role="tablist" aria-label="工作会话标签">
      <button class="tab ${activeTab === "proj" ? "active" : ""}" role="tab" aria-selected="${activeTab === "proj"}">
        ${avatarEng(14)}<span class="trunc">RoamBlocks 工程 Bot</span>
      </button>
      <button class="tab ${activeTab === "coord" ? "active" : ""}" role="tab" aria-selected="${activeTab === "coord"}">
        ${icon("git-branch", 13)}<span class="trunc">统筹</span><span class="tab-close">${icon("x", 12)}</span>
      </button>
      <button class="tab ${activeTab === "dev" ? "active" : ""}" role="tab" aria-selected="${activeTab === "dev"}">
        <span class="spin-ring" aria-hidden="true"></span><span class="trunc">开发 · 侧栏重构</span><span class="tab-close">${icon("x", 12)}</span>
      </button>
      <button class="tab ${activeTab === "review" ? "active" : ""}" role="tab" aria-selected="${activeTab === "review"}">
        ${icon("shield", 13)}<span class="trunc">独立审查 · #14</span><span class="tab-close">${icon("x", 12)}</span>
      </button>
      <button class="icon-btn" aria-label="新建工作会话">${icon("plus", 15)}</button>
    </div>
    <div class="top-right">
      <button class="icon-btn" aria-label="更多操作">${icon("more-horizontal", 16)}</button>
      <button class="icon-btn ${rightOpen ? "active" : ""}" aria-label="右侧面板">${icon("panel-right", 16)}</button>
      <span class="win-dot">—</span><span class="win-dot">□</span><span class="win-dot">×</span>
    </div>
  </header>`;
}

function renderTopbarSub(label) {
  return `<header class="topbar">
    <div style="display:flex;align-items:center;gap:8px;padding-left:10px">
      <button class="icon-btn" style="width:auto;padding:0 8px;gap:6px;font-size:12px" aria-label="返回工作台">${icon("arrow-left", 14)}<span>返回工作台</span></button>
      <span style="color:var(--line-strong)">/</span>
      <span style="font-size:13px;font-weight:500;color:var(--ink)">${label}</span>
    </div>
    <div class="top-right">
      <span class="win-dot">—</span><span class="win-dot">□</span><span class="win-dot">×</span>
    </div>
  </header>`;
}

function renderSidebar(activeSub = "mio") {
  return `<aside class="sidebar" aria-label="Mio 与项目 Bots">
    <div class="search-box">${icon("search", 14)}<span>搜索</span><kbd>⌘K</kbd></div>
    <div class="mio-zone">
      <button class="mio-entry ${activeSub === "mio" ? "active" : ""}" aria-current="${activeSub === "mio" ? "page" : "false"}">
        ${avatarMio(28)}
        <div class="bot-meta">
          <div class="bot-name-line"><span class="bot-name trunc">Mio</span><span class="bot-time tnum">10m</span></div>
          <div class="bot-sub trunc">已同步侧栏检查结果</div>
        </div>
      </button>
    </div>
    <div class="bots-zone">
      <div class="sec-head"><span>项目 Bots</span><button class="icon-btn" style="width:22px;height:22px" aria-label="新建项目 Bot">${icon("plus", 14)}</button></div>
      <div class="bot-list">
        <button class="bot-row active-parent ${activeSub === "proj" ? "active" : ""}" style="width:100%;text-align:left">
          ${avatarEng(28)}
          <div class="bot-meta">
            <div class="bot-name-line"><span class="bot-name trunc">RoamBlocks 工程 Bot</span><span class="bot-time tnum" style="display:inline-flex;align-items:center;gap:6px"><span class="beacon" aria-hidden="true"></span>2</span></div>
            <div class="bot-sub trunc">侧栏重构 · 审查中</div>
          </div>
        </button>
        <div class="sub-sessions">
          <button class="sub-row ${activeSub === "coord" ? "active" : ""}">
            ${icon("git-branch", 12)}<span class="trunc">统筹</span>
          </button>
          <div class="sub-workers">
            <button class="sub-row ${activeSub === "dev" ? "active" : ""}">
              <span class="spin-ring" aria-hidden="true"></span><span class="trunc">开发 · 侧栏重构</span>
            </button>
            <button class="sub-row ${activeSub === "review" ? "active" : ""}">
              <span class="beacon-warn" aria-hidden="true"></span><span class="trunc">独立审查 · #14</span>
            </button>
          </div>
        </div>
      </div>
    </div>
    <div class="sidebar-foot">
      <button class="foot-btn">${icon("plus", 14)}<span>新建项目 Bot</span></button>
    </div>
  </aside>`;
}

function renderRightTabs(active = "board") {
  const tabs = [
    ["board", "kanban", "看板"],
    ["history", "history", "历史"],
    ["browser", "globe", "浏览器"],
    ["terminal", "terminal", "终端"],
    ["files", "folder", "文件"],
  ];
  return `<div class="rp-head">
    <div class="rp-tabs" role="tablist" aria-label="Bot 面板">
      ${tabs.map(([id, ic, label]) => `<button class="rp-tab ${active === id ? "active" : ""}" role="tab" aria-selected="${active === id}">${icon(ic, 13)}<span>${label}</span></button>`).join("")}
    </div>
    <button class="icon-btn" style="width:24px;height:24px" aria-label="收起右侧栏">${icon("x", 14)}</button>
  </div>`;
}

function contextRing(pct = 28) {
  const r = 6;
  const c = 2 * Math.PI * r;
  const dash = ((pct / 100) * c).toFixed(1);
  return `<span class="ctx-ring tnum"><svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="${r}" fill="none" stroke="rgba(255,255,255,0.14)" stroke-width="1.8"/><circle cx="8" cy="8" r="${r}" fill="none" stroke="currentColor" stroke-width="1.8" stroke-dasharray="${dash} ${c.toFixed(1)}" transform="rotate(-90 8 8)" stroke-linecap="round"/></svg>${pct}%</span>`;
}

function renderComposer({ placeholder = "发消息，@ 或 /", model = "Claude Sonnet 4", effort = "高", pct = 28 } = {}) {
  return `<div class="composer">
    <div class="composer-input">${placeholder}</div>
    <div class="composer-bar">
      <div class="composer-tools">
        <button class="icon-btn" aria-label="添加附件">${icon("paperclip", 15)}</button>
      </div>
      <div class="composer-tools">
        <button class="pill-select"><span>${model}</span>${icon("chevron-down", 13)}</button>
        <button class="pill-select"><span>${effort}</span>${icon("chevron-down", 13)}</button>
        ${contextRing(pct)}
        <button class="send-btn" aria-label="发送">${icon("arrow-up", 14, "", "2")}</button>
      </div>
    </div>
  </div>`;
}

function renderSettingsNav(active) {
  return `<nav class="settings-nav" aria-label="设置分类">
    <div class="sn-group">
      <div class="sn-label">通用</div>
      <button class="sn-item ${active === "appearance" ? "active" : ""}">${icon("sliders", 15)}<span>外观与快捷键</span></button>
      <button class="sn-item ${active === "nodes" ? "active" : ""}" ${active === "nodes" ? 'aria-current="page"' : ""}>${icon("terminal", 15)}<span>服务器与登录</span></button>
      <button class="sn-item ${active === "updates" ? "active" : ""}">${icon("download", 15)}<span>版本与更新</span></button>
    </div>
    <div class="sn-group">
      <div class="sn-label">模型与额度</div>
      <button class="sn-item ${active === "providers" ? "active" : ""}" ${active === "providers" ? 'aria-current="page"' : ""}>${icon("cpu", 15)}<span>模型供应商</span></button>
      <button class="sn-item ${active === "roles" ? "active" : ""}">${icon("sliders", 15)}<span>角色与推理</span></button>
      <button class="sn-item ${active === "budget" ? "active" : ""}">${icon("activity", 15)}<span>用量与预算</span></button>
    </div>
    <div class="sn-group">
      <div class="sn-label">工作区</div>
      <button class="sn-item ${active === "bots" ? "active" : ""}">${icon("shield", 15)}<span>Bot 与权限</span></button>
      <button class="sn-item ${active === "channels" ? "active" : ""}">${icon("git-branch", 15)}<span>渠道与监听</span></button>
    </div>
  </nav>`;
}

function wrapDoc(title, buildBody) {
  usedIcons = new Set();
  usedAvatars = new Set();
  const bodyHtml = buildBody();
  const iconDefs = [...usedIcons]
    .map((name) => {
      const inner = icons[name]
        .map((p) => `<path d="${compactPath(p.d)}"${p.fill ? ` fill="${p.fill}"` : ""}/>`)
        .join("");
      return `<symbol id="k-${name}" viewBox="0 0 24 24">${inner}</symbol>`;
    })
    .join("");
  const avDefs = [...usedAvatars].map((k) => AVATAR_DEFS[k]).join("");
  const minCss = SHARED_CSS.replace(/\/\*[\s\S]*?\*\//g, "").replace(/\s+/g, " ").replace(/\s*([{}:;,>])\s*/g, "$1").trim();
  const minBody = bodyHtml.replace(/>\s+</g, "><").trim();
  // Safely extract @keyframes and @media blocks before flat dead-CSS stripping
  const kfBlocks = [];
  const mediaBlocks = [];
  let rest = "";
  for (let i = 0; i < minCss.length; ) {
    if (minCss.startsWith("@keyframes ", i) || minCss.startsWith("@media", i)) {
      const isKf = minCss.startsWith("@keyframes ", i);
      const braceStart = minCss.indexOf("{", i);
      if (braceStart === -1) break;
      let depth = 0;
      let j = braceStart;
      for (; j < minCss.length; j++) {
        if (minCss[j] === "{") depth++;
        else if (minCss[j] === "}") {
          depth--;
          if (depth === 0) { j++; break; }
        }
      }
      const block = minCss.slice(i, j);
      if (isKf) {
        const name = block.slice(11, block.indexOf("{")).trim();
        kfBlocks.push({ name, block });
      } else {
        mediaBlocks.push(block);
      }
      i = j;
    } else {
      const nextAt = minCss.indexOf("@", i);
      const end = nextAt === -1 ? minCss.length : nextAt;
      rest += minCss.slice(i, end);
      i = end;
    }
  }
  const keptTop = rest.replace(/([^{}]+)\{([^{}]*)\}/g, (full, sel) => {
    if (sel.startsWith(":root") || sel.includes("*")) return full;
    const classes = [...sel.matchAll(/\.([a-zA-Z0-9_-]+)/g)].map((m) => m[1]);
    if (classes.length === 0) return full;
    return classes.some((c) => minBody.includes(c)) ? full : "";
  });
  const keptKf = kfBlocks.filter((k) => keptTop.includes(k.name)).map((k) => k.block).join("");
  const keptCss = keptTop + keptKf + mediaBlocks.join("");
  return `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"/><meta name="viewport" content="width=device-width,initial-scale=1"/><title>${title}</title><style>${keptCss}</style></head><body><svg width="0" height="0" style="position:absolute;overflow:hidden" aria-hidden="true"><defs>${iconDefs}${avDefs}</defs></svg>${minBody}</body></html>`;
}

// ---------------------------------------------------------------------------
// Screen 10: 项目文件与代码差异 · Worktree 目录与 Diff
// ---------------------------------------------------------------------------
const s10 = wrapDoc("项目文件与代码差异 · Worktree 目录与 Diff", () => `<div class="app">
  ${renderTopbarChat("dev", true)}
  <div class="body browser-wide">
    ${renderRail("chat")}
    ${renderSidebar("dev")}
    <main class="canvas" aria-label="开发 · 侧栏重构">
      <div class="ctx-strip">
        <div class="ctx-strip-left">
          ${icon("git-branch", 13)}
          <span style="color:var(--ink);font-weight:500">wt/sidebar-cleanup</span>
          <span style="color:var(--ink-3)">·</span>
          <span class="tnum">3 个文件已修改</span>
          <span class="spin-ring" aria-hidden="true" style="margin-left:4px"></span>
          <span class="live-shimmer">开发中</span>
        </div>
        <button class="ctx-link tnum"><span>#12 侧栏与看板去杂乱</span>${icon("arrow-up-right", 13)}</button>
      </div>

      <div class="chat-scroll">
        <div class="chat-col">
          <div class="msg-user-wrap">
            <div class="msg-user">改完后把侧栏和分页条的 Diff 列在右侧，我核对完就交给独立审查。</div>
          </div>
          <div class="msg-bot">
            <div class="msg-head">${avatarEng(24)}<strong>RoamBlocks 工程 Bot</strong><span class="tnum">19:14</span></div>
            <div class="msg-body">
              <button class="tool-row" aria-expanded="false">
                ${icon("file-code", 14)}
                <span class="tool-cmd trunc">git diff --stat wt/sidebar-cleanup</span>
                <span class="tool-meta tnum">+34 -18 ${icon("check", 13)}</span>
              </button>
              <p class="prose">已在独立工作树 <code>wt/sidebar-cleanup</code> 完成清理：去掉侧栏嵌套边框，固定历史底部分页条高度为 <code>42px</code>，并保留原仓库主分支未改动。</p>
              <p class="prose">右侧「文件」面板已定位到 <code>ui/tone/sidebar.css</code>，可直接核对 3 处改动。</p>
              <div class="msg-actions">
                <button class="icon-btn" style="width:26px;height:26px" aria-label="复制">${icon("copy", 14)}</button>
                <button class="icon-btn" style="width:26px;height:26px" aria-label="重试">${icon("rotate-ccw", 14)}</button>
              </div>
            </div>
          </div>
        </div>
      </div>

      <div class="composer-dock">
        ${renderComposer({ model: "Claude Opus 4", effort: "高", pct: 41 })}
      </div>
    </main>

    <aside class="rpanel" aria-label="项目文件与 Diff">
      ${renderRightTabs("files")}
      <div class="wt-bar">
        <div class="wt-branch">${icon("git-branch", 13)}<span class="trunc">wt/sidebar-cleanup</span></div>
        <div class="seg" role="tablist" aria-label="文件视图">
          <button class="seg-btn active" role="tab" aria-selected="true">变更 3</button>
          <button class="seg-btn" role="tab" aria-selected="false">全部文件</button>
        </div>
      </div>
      <div class="file-list" role="listbox" aria-label="变更文件">
        <button class="file-row active" role="option" aria-selected="true">
          ${icon("file-code", 14)}<span class="trunc">ui/tone/sidebar.css</span>
          <span class="file-stat tnum"><span class="stat-add">+18</span><span class="stat-del">-9</span></span>
        </button>
        <button class="file-row" role="option" aria-selected="false">
          ${icon("file-code", 14)}<span class="trunc">ui/tone/pager.tsx</span>
          <span class="file-stat tnum"><span class="stat-add">+12</span><span class="stat-del">-4</span></span>
        </button>
        <button class="file-row" role="option" aria-selected="false">
          ${icon("file-code", 14)}<span class="trunc">plugins/bridge/client.ts</span>
          <span class="file-stat tnum"><span class="stat-add">+4</span><span class="stat-del">-5</span></span>
        </button>
      </div>
      <div class="diff-pane">
        <div class="diff-head">
          <span class="trunc">ui/tone/sidebar.css</span>
          <span class="tnum" style="color:var(--ink-3)">UTF-8</span>
        </div>
        <div class="diff-body" tabindex="0" aria-label="代码差异">
          <span class="dl dl-hunk">@@ -18,14 +18,13 @@ .mio-zone {</span>
          <span class="dl dl-ctx">  padding: 2px 6px 10px;</span>
          <span class="dl dl-del">- border: 1px solid var(--line-strong);</span>
          <span class="dl dl-del">- border-radius: 10px;</span>
          <span class="dl dl-add">+ border-bottom: 1px solid var(--line);</span>
          <span class="dl dl-add">+ margin-bottom: 4px;</span>
          <span class="dl dl-ctx"> }</span>
          <span class="dl dl-hunk">@@ -44,10 +43,12 @@ .bot-row {</span>
          <span class="dl dl-ctx">  display: flex;</span>
          <span class="dl dl-del">- background: var(--bg-elevated);</span>
          <span class="dl dl-add">+ background: transparent;</span>
          <span class="dl dl-add">+ transition: background-color 140ms ease;</span>
          <span class="dl dl-ctx"> }</span>
          <span class="dl dl-add">.bot-row:hover { background: var(--bg-hover); }</span>
        </div>
        <button class="fold-btn" aria-expanded="false">${icon("chevron-down", 13)}<span>展开完整文件（剩余 48 行）</span></button>
      </div>
      <div class="br-status-bar">
        <span class="trunc">owner/RoamBlocks · 独立工作树</span>
        <button class="kbd-chip">${icon("globe", 12)}<span>切至内置浏览器 ⌘B</span></button>
      </div>
    </aside>
  </div>
</div>`);

// ---------------------------------------------------------------------------
// Screen 11: 任务详情与回溯 · 验收标准与多轮记录
// ---------------------------------------------------------------------------
const s11 = wrapDoc("任务详情与回溯 · 验收标准与多轮记录", () => `<div class="app">
  ${renderTopbarChat("none", true)}
  <div class="body detail-mode">
    ${renderRail("board")}
    ${renderSidebar("none")}
    <main class="page-main" aria-label="任务 #12 详情">
      <div class="page-head">
        <div class="page-title-wrap">
          <button class="btn-ghost" style="padding:0 4px 0 0">${icon("arrow-left", 14)}<span>看板</span></button>
          <span style="color:var(--line-strong)">/</span>
          <h1 class="page-title tnum">#12 侧栏与看板去杂乱</h1>
          <span class="page-count" style="display:inline-flex;align-items:center;gap:6px"><span class="spin-ring" aria-hidden="true"></span><span class="live-shimmer">进行中 · 第 2 轮</span></span>
        </div>
        <div class="page-actions">
          <button class="btn-sec">退回修改</button>
          <button class="btn-pri">${icon("check", 13)}<span>验收结案</span></button>
        </div>
      </div>

      <div class="page-scroll" tabindex="0" aria-label="任务内容与时间线">
        <div class="doc-wrap">
          <div class="kv-table">
            <div class="kv-row"><span class="kv-k">负责人</span><span class="kv-v">${avatarEng(16)}<span style="color:var(--ink);font-weight:500">RoamBlocks 工程 Bot</span></span></div>
            <div class="kv-row"><span class="kv-k">关联会话</span><span class="kv-v">${icon("git-branch", 13)}<span style="color:var(--ink)">统筹 / 开发 · 侧栏重构</span>${icon("arrow-up-right", 12)}</span></div>
            <div class="kv-row"><span class="kv-k">工作树</span><span class="kv-v" style="font-family:var(--mono)">wt/sidebar-cleanup</span></div>
            <div class="kv-row"><span class="kv-k">独立审查</span><span class="kv-v"><span class="sdot ok"></span><span>独立审查 #14 已通过</span></span></div>
          </div>

          <section aria-label="验收标准">
            <div class="st-sec-title">验收标准（3 / 4）</div>
            <div class="check-list">
              <div class="check-row"><span class="check-box done">${icon("check", 11)}</span><span>Mio 与项目 Bots 物理隔离，执行会话缩进挂在统筹下</span></div>
              <div class="check-row"><span class="check-box done">${icon("check", 11)}</span><span>侧栏与看板去掉嵌套边框卡片（TONE-020 为 0）</span></div>
              <div class="check-row"><span class="check-box done">${icon("check", 11)}</span><span>1440×900 与 390×844 实图复核无裁切溢出</span></div>
              <div class="check-row"><span class="check-box"></span><span style="color:var(--ink-2)">站长确认后批准热更新并保留 v0.3.15 快照</span></div>
            </div>
            <div style="margin-top:12px">
              <div class="fold-mask" style="max-height:84px;font-size:12px;color:var(--ink-3);line-height:1.65">
                背景说明：本轮沿用 Tone UI v1.3 90/9/1 无框深色基线，图标统一为 Kubai Line（1.5px 描边）。历史会话列表改为底边固定 42px 分页条，避免无限滚动导致返回丢位或页脚漂移。后续前端迁移可直接按此结构拆分为组件。
              </div>
              <button class="fold-btn-plain" aria-expanded="false">${icon("chevron-down", 12)}<span>展开完整说明</span></button>
            </div>
          </section>

          <section aria-label="多轮执行与补证">
            <div class="st-sec-title" style="margin-bottom:12px">多轮执行与补证</div>
            <div class="tl-list">
              <div class="tl-item">
                ${avatarEng(20)}
                <div class="tl-main">
                  <div class="tl-meta"><strong>RoamBlocks 工程 Bot</strong><span class="tnum">19:31</span></div>
                  <div class="tl-text">完成第 2 轮补证：附 1440×900 实测截图，独立审查 #14 通过，等待站长验收。</div>
                </div>
              </div>
              <div class="tl-item">
                ${avatarMio(20)}
                <div class="tl-main">
                  <div class="tl-meta"><strong>Mio</strong><span class="tnum">19:18</span></div>
                  <div class="tl-text">已核对 3 项自动检查并同步给独立审查线程，未触碰正式窗口。</div>
                </div>
              </div>
              <div class="tl-item">
                ${avatarEng(20)}
                <div class="tl-main">
                  <div class="tl-meta"><strong>RoamBlocks 工程 Bot</strong><span class="tnum">18:56</span></div>
                  <div class="tl-text">第 1 轮改动完成（+34 -18），沿用工作树 wt/sidebar-cleanup。</div>
                </div>
              </div>
            </div>
            <button class="fold-btn-plain" style="margin-top:12px">${icon("chevron-down", 12)}<span>再显示 4 条</span></button>
          </section>
        </div>
      </div>
    </main>

    <aside class="rpanel" aria-label="交付与检查">
      <div class="rp-head" style="padding:0 16px">
        <span style="font-size:13px;font-weight:600;color:var(--ink)">交付与检查</span>
        <span class="tnum" style="font-size:12px;color:var(--dot-ok)">全部通过</span>
      </div>
      <div class="rp-body">
        <div>
          <div class="st-sec-title">自动检查</div>
          <div class="st-rows">
            <div class="st-row" style="padding:10px 0"><span style="font-size:12px;color:var(--ink)">typecheck</span><span class="tnum" style="font-size:12px;color:var(--dot-ok)">通过 · 2.1s</span></div>
            <div class="st-row" style="padding:10px 0"><span style="font-size:12px;color:var(--ink)">guard.mjs all</span><span class="tnum" style="font-size:12px;color:var(--dot-ok)">0 告警</span></div>
            <div class="st-row" style="padding:10px 0"><span style="font-size:12px;color:var(--ink)">tone audit</span><span class="tnum" style="font-size:12px;color:var(--dot-ok)">MUST 0</span></div>
          </div>
        </div>
        <div>
          <div class="st-sec-title">改动文件（3）</div>
          <div class="st-rows">
            <div class="st-row" style="padding:10px 0"><span class="trunc" style="font-family:var(--mono);font-size:12px;color:var(--ink-2)">ui/tone/sidebar.css</span><span class="file-stat tnum"><span class="stat-add">+18</span><span class="stat-del">-9</span></span></div>
            <div class="st-row" style="padding:10px 0"><span class="trunc" style="font-family:var(--mono);font-size:12px;color:var(--ink-2)">ui/tone/pager.tsx</span><span class="file-stat tnum"><span class="stat-add">+12</span><span class="stat-del">-4</span></span></div>
            <div class="st-row" style="padding:10px 0"><span class="trunc" style="font-family:var(--mono);font-size:12px;color:var(--ink-2)">plugins/bridge/client.ts</span><span class="file-stat tnum"><span class="stat-add">+4</span><span class="stat-del">-5</span></span></div>
          </div>
        </div>
      </div>
      <div class="rp-foot">
        <div class="note-input">${icon("plus", 14)}<span>添加验收意见或退回原因…</span></div>
      </div>
    </aside>
  </div>
</div>`);

// ---------------------------------------------------------------------------
// Screen 12: Bot 右键菜单与设置 · 身份、目录与改码授权
// ---------------------------------------------------------------------------
const s12 = wrapDoc("Bot 右键菜单与设置 · 身份、目录与改码授权", () => `<div class="app">
  ${renderTopbarChat("proj", false)}
  <div class="body focus-mode">
    ${renderRail("chat")}
    ${renderSidebar("proj")}

    <main class="settings-main" aria-label="Bot 设置">
      <div class="settings-inner" style="max-width:680px">
        <div class="st-head">
          <div>
            <h1 class="st-title">RoamBlocks 工程 Bot · Bot 设置</h1>
            <p class="st-sub">右键任意项目 Bot 可直接打开此配置页。</p>
          </div>
          <button class="btn-pri" style="height:30px;padding:0 14px">保存配置</button>
        </div>

        <div class="st-rows">
          <div class="st-row">
            <div class="st-row-left">
              <div class="st-row-title">头像</div>
              <div class="st-row-desc">在侧栏与会话顶栏保持一致</div>
            </div>
            <div class="av-picker" role="radiogroup" aria-label="选择 Bot 头像">
              <button class="av-opt selected" aria-checked="true">${avatarEng(32)}</button>
              <button class="av-opt" aria-checked="false">${avatar("bot2", 32)}</button>
              <button class="av-opt" aria-checked="false">${avatar("bot3", 32)}</button>
              <button class="av-opt" aria-checked="false">${avatarMio(32)}</button>
            </div>
          </div>

          <div class="st-row">
            <div class="st-row-left">
              <div class="st-row-title">Bot 名称</div>
              <div class="st-row-desc">用于直聊与任务归属标识</div>
            </div>
            <div class="st-input">RoamBlocks 工程 Bot</div>
          </div>

          <div class="st-row">
            <div class="st-row-left">
              <div class="st-row-title">获准项目目录</div>
              <div class="st-row-desc">仅可见并操作所选仓库目录</div>
            </div>
            <div class="st-controls">
              <span style="font-family:var(--mono);font-size:12px;color:var(--ink-2)">owner/RoamBlocks</span>
              <button class="btn-sec">${icon("folder", 13)}<span>选择目录</span></button>
            </div>
          </div>

          <div class="st-row">
            <div class="st-row-left">
              <div class="st-row-title">独立 Git 工作树</div>
              <div class="st-row-desc">同一任务续派沿用原目录，不污染主分支</div>
            </div>
            <button class="switch" role="switch" aria-checked="true" aria-label="独立 Git 工作树"></button>
          </div>

          <div class="st-row">
            <div class="st-row-left">
              <div class="st-row-title">源码修改权限</div>
              <div class="st-row-desc">改码需经站长明确交办，不自动合并发布</div>
            </div>
            <div class="seg" role="tablist" aria-label="权限级别">
              <button class="seg-btn" role="tab" aria-selected="false">仅只读</button>
              <button class="seg-btn active" role="tab" aria-selected="true">允许改源码</button>
            </div>
          </div>

          <div class="st-row">
            <div class="st-row-left">
              <div class="st-row-title">PR 强制独立审查</div>
              <div class="st-row-desc">未通过时自动退回原开发线程补证</div>
            </div>
            <button class="switch" role="switch" aria-checked="true" aria-label="PR 强制独立审查"></button>
          </div>

          <div class="st-row">
            <div class="st-row-left">
              <div class="st-row-title">默认模型与推理</div>
              <div class="st-row-desc">直聊与统筹会话的初始档位</div>
            </div>
            <div class="st-controls">
              <button class="st-select"><span>Claude Opus 4</span>${icon("chevron-down", 13)}</button>
              <button class="st-select sm"><span>高</span>${icon("chevron-down", 13)}</button>
            </div>
          </div>
        </div>

        <div style="display:flex;align-items:center;justify-content:space-between;padding-top:6px">
          <span style="font-size:12px;color:var(--ink-3)">仅监听 127.0.0.1，不自动开启外部渠道</span>
          <div style="display:flex;gap:8px">
            <button class="btn-sec" style="height:32px;padding:0 14px">取消</button>
            <button class="btn-pri" style="height:32px;padding:0 14px">保存配置</button>
          </div>
        </div>
      </div>
    </main>
  </div>

  <div class="ctx-menu" role="menu" aria-label="Bot 右键菜单">
    <button class="ctx-item active" role="menuitem">${icon("settings", 14)}<span>Bot 设置</span></button>
    <button class="ctx-item" role="menuitem">${icon("git-branch", 14)}<span>新建统筹会话</span></button>
    <button class="ctx-item" role="menuitem">${icon("folder", 14)}<span>打开项目目录</span></button>
    <button class="ctx-item" role="menuitem">${icon("terminal", 14)}<span>独立安全终端</span></button>
    <div class="ctx-sep" role="separator"></div>
    <button class="ctx-item" role="menuitem">${icon("clock", 14)}<span>暂停监听</span></button>
    <button class="ctx-item danger" role="menuitem">${icon("x", 14)}<span>移除此 Bot</span></button>
  </div>
</div>`);

// ---------------------------------------------------------------------------
// Screen 13: 独立记忆中心 · 偏好、事项与候选确认
// ---------------------------------------------------------------------------
const s13 = wrapDoc("独立记忆中心 · 偏好、事项与候选确认", () => `<div class="app">
  ${renderTopbarChat("none", true)}
  <div class="body sched-mode">
    ${renderRail("memory")}
    <nav class="settings-nav" aria-label="记忆分类">
      <div class="sn-group">
        <div class="sn-label">记忆范围</div>
        <button class="sn-item">${icon("brain", 15)}<span>全部记忆</span><span class="sn-cnt tnum">18</span></button>
        <button class="sn-item">${icon("sliders", 15)}<span>个人偏好</span><span class="sn-cnt tnum">7</span></button>
        <button class="sn-item">${icon("file-text", 15)}<span>事项资料</span><span class="sn-cnt tnum">8</span></button>
        <button class="sn-item active" aria-current="page">${icon("check", 15)}<span>候选待确认</span><span class="sn-cnt tnum" style="color:var(--dot-live);display:inline-flex;align-items:center;gap:6px"><span class="beacon" aria-hidden="true"></span>3</span></button>
      </div>
      <div class="sn-group">
        <div class="sn-label">策略</div>
        <button class="sn-item">${icon("shield", 15)}<span>提取与召回授权</span></button>
      </div>
    </nav>

    <main class="page-main" aria-label="候选记忆与已生效记忆">
      <div class="page-head">
        <div class="page-title-wrap">
          <h1 class="page-title">候选待确认</h1>
          <span class="page-count">3 条 · 确认前不参与自动召回</span>
        </div>
        <div class="page-actions">
          <div class="seg" role="tablist" aria-label="范围筛选">
            <button class="seg-btn active" role="tab" aria-selected="true">全部</button>
            <button class="seg-btn" role="tab" aria-selected="false">个人</button>
            <button class="seg-btn" role="tab" aria-selected="false">事项</button>
          </div>
        </div>
      </div>

      <div class="page-scroll" tabindex="0" aria-label="记忆列表">
        <div class="doc-wrap">
          <div>
            <div class="mem-row">
              <div class="mem-main">
                <div class="mem-title"><span>独立 PTY 密码严禁写入上下文</span><span class="tag-pill">事项资料</span></div>
                <div class="mem-desc">服务器 sudo 与 ssh 登录仅走直连终端，日志与会话摘要均不记录按键。</div>
                <div class="mem-meta"><span>来源：RoamBlocks 工程 Bot</span><span>·</span><span class="tnum">今天 19:26</span></div>
              </div>
              <div class="st-controls">
                <button class="btn-sec">忽略</button>
                <button class="btn-pri">纳入记忆</button>
              </div>
            </div>
            <div class="mem-row">
              <div class="mem-main">
                <div class="mem-title"><span>长列表按读者意图分流延续方式</span><span class="tag-pill">个人偏好</span></div>
                <div class="mem-desc">查行用分页，长文用 72px 渐隐展开，纯浏览才用滚动加载。</div>
                <div class="mem-meta"><span>来源：Mio</span><span>·</span><span class="tnum">今天 18:12</span></div>
              </div>
              <div class="st-controls">
                <button class="btn-sec">忽略</button>
                <button class="btn-pri">纳入记忆</button>
              </div>
            </div>
          </div>

          <div>
            <div style="display:flex;align-items:center;justify-content:space-between;padding-bottom:8px;border-bottom:1px solid var(--line)">
              <span style="font-size:12px;font-weight:500;color:var(--ink-3)">已生效记忆（18）</span>
              <button class="btn-ghost" style="height:24px">${icon("git-branch", 12)}<span>归并相似项</span></button>
            </div>
            <div class="mem-row selected">
              <div class="mem-main">
                <div class="mem-title"><span>高代价批量重置用 Pop Confirm</span><span class="tag-pill">个人偏好</span></div>
                <div class="mem-desc">低代价可逆操作直接生效并提供 Undo Toast。</div>
                <div class="mem-meta tnum"><span>v3</span><span>·</span><span>今天更新</span></div>
              </div>
            </div>
            <div class="mem-row">
              <div class="mem-main">
                <div class="mem-title"><span>默认深色无框极简风格</span><span class="tag-pill">个人偏好</span></div>
                <div class="mem-desc">遵循 Tone UI v1.3 90/9/1，用底色差与 1px 细线替代嵌套边框。</div>
                <div class="mem-meta tnum"><span>v2</span><span>·</span><span>2 天前</span></div>
              </div>
            </div>
          </div>
        </div>
      </div>

      <div style="padding:8px 28px 10px;display:flex;justify-content:center;flex-shrink:0">
        <div class="undo-toast" role="status" aria-live="polite">
          <span style="display:inline-flex;align-items:center;gap:8px">${icon("brain", 14)}<span>已忽略 1 条候选记忆</span></span>
          <button class="undo-btn">${icon("undo-2", 12)}<span>撤回</span></button>
        </div>
      </div>

      <nav class="pager" aria-label="记忆分页">
        <span class="pager-info tnum">1–10 / 18</span>
        <div class="pager-slots">
          <button class="pg-btn" disabled aria-label="上一页">${icon("chevron-left", 13)}</button>
          <button class="pg-btn current" aria-current="page">1</button>
          <button class="pg-btn">2</button>
          <button class="pg-btn" aria-label="下一页">${icon("chevron-right", 13)}</button>
        </div>
      </nav>
    </main>

    <aside class="rpanel" aria-label="记忆详情与版本历史">
      <div class="rp-head" style="padding:0 16px">
        <span style="font-size:13px;font-weight:600;color:var(--ink)">记忆详情</span>
        <button class="btn-ghost" style="color:var(--ink-3)">遗忘</button>
      </div>
      <div class="rp-body">
        <div>
          <div style="font-size:14px;font-weight:600;color:var(--ink)">高代价批量重置用 Pop Confirm</div>
          <div style="margin-top:6px;display:flex;align-items:center;gap:8px"><span class="tag-pill">个人偏好</span><span class="tnum" style="font-size:12px;color:var(--ink-3)">版本 v3</span></div>
        </div>
        <div class="well-edit">低代价且存在批量连续取消的场景直接生效并添加 Undo Toast；有一定代价的批量操作使用就地 Pop Confirm。</div>
        <div>
          <div class="st-sec-title" style="margin-bottom:8px">版本历史</div>
          <div class="st-rows">
            <div class="st-row" style="padding:10px 0">
              <div class="st-row-left"><div style="font-size:12px;color:var(--ink)">v3 · 当前版本</div><div class="st-row-desc tnum">今天 17:40 · 合并自会话 #12</div></div>
            </div>
            <div class="st-row" style="padding:10px 0">
              <div class="st-row-left"><div style="font-size:12px;color:var(--ink-2)">v2 · 补充批量取消规则</div><div class="st-row-desc tnum">3 天前</div></div>
              <button class="btn-ghost">恢复</button>
            </div>
            <div class="st-row" style="padding:10px 0">
              <div class="st-row-left"><div style="font-size:12px;color:var(--ink-2)">v1 · 初始记录</div><div class="st-row-desc tnum">1 周前</div></div>
              <button class="btn-ghost">恢复</button>
            </div>
          </div>
        </div>
      </div>
      <div class="rp-foot" style="display:flex;justify-content:flex-end;gap:8px">
        <button class="btn-sec">取消</button>
        <button class="btn-pri">保存修正</button>
      </div>
    </aside>
  </div>
</div>`);

// ---------------------------------------------------------------------------
// Screen 14: 更新回退与审批队列 · 版本控制与待批事项
// ---------------------------------------------------------------------------
const s14 = wrapDoc("更新回退与审批队列 · 版本控制与待批事项", () => `<div class="app">
  ${renderTopbarChat("none", true)}
  <div class="body update-mode">
    ${renderRail("update")}
    <nav class="settings-nav" aria-label="更新与审批分类">
      <div class="sn-group">
        <div class="sn-label">发布与回退</div>
        <button class="sn-item active" aria-current="page">${icon("download", 15)}<span>版本更新</span><span class="sn-cnt" style="color:var(--dot-live)">新</span></button>
        <button class="sn-item">${icon("history", 15)}<span>历史快照</span><span class="sn-cnt tnum">3</span></button>
      </div>
      <div class="sn-group">
        <div class="sn-label">人工确认</div>
        <button class="sn-item">${icon("shield", 15)}<span>待批事项</span><span class="sn-cnt tnum">2</span></button>
      </div>
    </nav>

    <main class="page-main" aria-label="版本更新与快照回退">
      <div class="page-head">
        <div class="page-title-wrap">
          <h1 class="page-title tnum">v0.3.17 可用</h1>
          <span class="page-count tnum">当前运行 v0.3.16 · 仅站长点击后安装</span>
        </div>
        <button class="btn-pri" style="height:32px;padding:0 14px">${icon("download", 13)}<span>升级并热更新</span></button>
      </div>

      <div class="page-scroll" tabindex="0" aria-label="更新内容与历史快照">
        <div class="doc-wrap">
          <section aria-label="本版变更">
            <div class="st-sec-title">v0.3.17 变更摘要</div>
            <div class="st-rows">
              <div class="st-row" style="padding:11px 0"><span style="font-size:13px;color:var(--ink)">修复独立 PTY 终端在 1440px 下缩放折行问题</span><span class="tnum" style="font-size:12px;color:var(--ink-3)">#16</span></div>
              <div class="st-row" style="padding:11px 0"><span style="font-size:13px;color:var(--ink)">右侧工作区新增项目文件与 Worktree Diff 视图</span><span class="tnum" style="font-size:12px;color:var(--ink-3)">#15</span></div>
              <div class="st-row" style="padding:11px 0"><span style="font-size:13px;color:var(--ink)">会话历史底边固定 42px 分页条支持键盘导航</span><span class="tnum" style="font-size:12px;color:var(--ink-3)">#10</span></div>
            </div>
          </section>

          <section aria-label="已保留的历史快照" style="padding-bottom:130px">
            <div class="st-sec-title">已保留的历史快照</div>
            <div class="snap-row">
              <div class="st-row-left">
                <div class="st-row-title tnum"><span>v0.3.16</span><span class="tag-pill" style="color:var(--dot-ok)">当前运行</span></div>
                <div class="st-row-desc tnum">今天 14:12 · 92 个已验证文件</div>
              </div>
              <span style="font-size:12px;color:var(--ink-3)">无需操作</span>
            </div>

            <div class="snap-row">
              <div class="st-row-left">
                <div class="st-row-title tnum"><span>v0.3.15</span><span class="tag-pill">可回退</span></div>
                <div class="st-row-desc tnum">昨天 21:05 · 上一稳定版快照</div>
              </div>
              <button class="btn-sec" aria-expanded="true">${icon("rotate-ccw", 12)}<span>回退到此版本</span></button>

              <div class="pop-confirm" role="alertdialog" aria-label="确认回退版本">
                <div class="pop-title tnum">回退到 v0.3.15？</div>
                <div class="pop-desc">将替换当前工作台 UI 插件，保留所有会话记录与草稿。</div>
                <div class="pop-actions">
                  <button class="btn-sec">取消</button>
                  <button class="btn-pri">确认回退</button>
                </div>
              </div>
            </div>

            <div class="snap-row">
              <div class="st-row-left">
                <div class="st-row-title tnum"><span>v0.3.14</span></div>
                <div class="st-row-desc tnum">3 天前 · 已归档快照</div>
              </div>
              <button class="btn-ghost">查看清单</button>
            </div>
          </section>
        </div>
      </div>
    </main>

    <aside class="rpanel" aria-label="待批事项队列">
      <div class="rp-head" style="padding:0 16px">
        <span style="display:inline-flex;align-items:center;gap:7px;font-size:13px;font-weight:600;color:var(--ink)">${icon("shield", 14)}<span>待批事项</span></span>
        <span class="tnum" style="font-size:12px;color:var(--dot-warn);display:inline-flex;align-items:center;gap:6px"><span class="beacon-warn" aria-hidden="true"></span><span>2 项待定</span></span>
      </div>
      <div class="rp-body" style="padding:6px 16px">
        <div class="ap-item">
          <div class="ap-item-head"><span>#14 正式环境热更新</span><span class="tnum" style="font-size:12px;color:var(--ink-3)">19:31</span></div>
          <div class="ap-item-desc">RoamBlocks 工程 Bot 请求应用当前窗口 UI 插件，自动保留 v0.3.16 快照。</div>
          <div class="ap-item-foot">
            <span class="kv-v">${avatarEng(16)}<span style="font-size:12px;color:var(--ink-3)">独立审查已通过</span></span>
            <div style="display:flex;gap:6px">
              <button class="btn-sec">拒绝</button>
              <button class="btn-pri">批准</button>
            </div>
          </div>
        </div>
        <div class="ap-item">
          <div class="ap-item-head"><span>新增独立终端依赖包</span><span class="tnum" style="font-size:12px;color:var(--ink-3)">18:45</span></div>
          <div class="ap-item-desc">开发 · 终端接入需在前端子目录新增 xterm 渲染依赖，仅限本机运行。</div>
          <div class="ap-item-foot">
            <button class="btn-ghost" style="padding:0">查看详情 ${icon("arrow-up-right", 12)}</button>
            <div style="display:flex;gap:6px">
              <button class="btn-sec">拒绝</button>
              <button class="btn-pri">批准</button>
            </div>
          </div>
        </div>
      </div>
    </aside>
  </div>
</div>`);

// ---------------------------------------------------------------------------
// Screen 15: 设置中心 · 模型供应商与用量预算
// ---------------------------------------------------------------------------
const s15 = wrapDoc("设置中心 · 模型供应商与用量预算", () => `<div class="app">
  ${renderTopbarSub("设置")}
  <div class="body settings-mode">
    ${renderRail("settings")}
    ${renderSettingsNav("providers")}
    <main class="settings-main" aria-label="模型供应商与用量预算">
      <div class="settings-inner">
        <div class="st-head">
          <div>
            <h1 class="st-title">模型供应商与用量</h1>
            <p class="st-sub">管理模型接入端点与月度用量熔断上限。</p>
          </div>
          <button class="btn-pri" style="height:30px">${icon("plus", 13)}<span>添加供应商</span></button>
        </div>

        <div>
          <div class="st-sec-title">已接入供应商</div>
          <div class="st-rows">
            <div class="st-row">
              <div class="st-row-left">
                <div class="st-row-title"><span class="beacon ok" aria-hidden="true"></span><span>Anthropic</span></div>
                <div class="st-row-desc tnum">直连 · Claude Opus 4 / Sonnet 4 / Haiku 4 · 延迟 310ms</div>
              </div>
              <button class="btn-sec">配置</button>
            </div>
            <div class="st-row">
              <div class="st-row-left">
                <div class="st-row-title"><span class="beacon ok" aria-hidden="true"></span><span>OpenAI</span></div>
                <div class="st-row-desc tnum">直连 · GPT-5（用于独立审查隔离）· 延迟 280ms</div>
              </div>
              <button class="btn-sec">配置</button>
            </div>
            <div class="st-row">
              <div class="st-row-left">
                <div class="st-row-title"><span class="beacon ok" aria-hidden="true"></span><span>本机兼容网关</span></div>
                <div class="st-row-desc tnum" style="font-family:var(--mono)">127.0.0.1:4173/v1 · 仅本机回环</div>
              </div>
              <button class="btn-sec">配置</button>
            </div>
          </div>
        </div>

        <div>
          <div class="st-sec-title">月度预算与熔断</div>
          <div style="padding:16px 0;border-bottom:1px solid var(--line)">
            <div style="display:flex;align-items:baseline;justify-content:space-between">
              <span style="font-size:13px;font-weight:500;color:var(--ink)">本月已用额度</span>
              <span class="tnum" style="font-size:12px;color:var(--ink-2)">42% · 12.6M / 30M tokens</span>
            </div>
            <div class="meter-track" role="progressbar" aria-valuenow="42" aria-valuemin="0" aria-valuemax="100"><div class="meter-fill" style="width:42%"></div></div>
            <div class="tnum" style="font-size:12px;color:var(--ink-3);margin-top:8px">重置日期：下月 1 日 · 日常对话 4.1M · 统筹与审查 8.5M</div>
          </div>
          <div class="st-rows">
            <div class="st-row">
              <div class="st-row-left">
                <div class="st-row-title">80% 用量提醒</div>
                <div class="st-row-desc">达到阈值时在顶栏轻提示，不中断当前任务</div>
              </div>
              <button class="switch" role="switch" aria-checked="true" aria-label="80% 用量提醒"></button>
            </div>
            <div class="st-row">
              <div class="st-row-left">
                <div class="st-row-title">超额暂停后台巡检</div>
                <div class="st-row-desc">仍保留 Mio 日常对话与手动触发能力</div>
              </div>
              <button class="switch" role="switch" aria-checked="true" aria-label="超额暂停后台巡检"></button>
            </div>
          </div>
        </div>
      </div>
    </main>
  </div>
</div>`);

// ---------------------------------------------------------------------------
// Screen 16: 设置中心 · 运行节点、终端与外部渠道
// ---------------------------------------------------------------------------
const s16 = wrapDoc("设置中心 · 运行节点、终端与外部渠道", () => `<div class="app">
  ${renderTopbarSub("设置")}
  <div class="body settings-mode">
    ${renderRail("settings")}
    ${renderSettingsNav("nodes")}
    <main class="settings-main" aria-label="运行节点与外部渠道">
      <div class="settings-inner">
        <div class="st-head">
          <div>
            <h1 class="st-title">服务器、节点与渠道</h1>
            <p class="st-sub">管理本机桥接、独立安全终端主机与事件监听渠道。</p>
          </div>
          <button class="btn-pri" style="height:30px">${icon("plus", 13)}<span>添加节点</span></button>
        </div>

        <div>
          <div class="st-sec-title">运行节点与桥接</div>
          <div class="st-rows">
            <div class="st-row">
              <div class="st-row-left">
                <div class="st-row-title"><span class="beacon ok" aria-hidden="true"></span><span>本机运行节点</span><span class="tag-pill">仅本机监听</span></div>
                <div class="st-row-desc tnum">127.0.0.1:4173 · 桥接插件 v1 已连接 · 禁止远程暴露</div>
              </div>
              <button class="btn-sec">诊断</button>
            </div>
            <div class="st-row">
              <div class="st-row-left">
                <div class="st-row-title"><span class="sdot"></span><span>云端常驻节点</span></div>
                <div class="st-row-desc">电脑关机后继续执行长任务（第二期启用）</div>
              </div>
              <button class="btn-sec">配置</button>
            </div>
          </div>
        </div>

        <div>
          <div class="st-sec-title">独立终端主机（PTY）</div>
          <div class="st-rows">
            <div class="st-row">
              <div class="st-row-left">
                <div class="st-row-title">${icon("terminal", 14)}<span>prod-srv</span></div>
                <div class="st-row-desc">SSH 直连 · 密码仅输入 PTY，不落盘、不进模型上下文</div>
              </div>
              <div class="st-controls">
                <button class="btn-ghost">测试连接</button>
                <button class="btn-sec">编辑</button>
              </div>
            </div>
            <div class="st-row">
              <div class="st-row-left">
                <div class="st-row-title">${icon("terminal", 14)}<span>local-pwsh</span></div>
                <div class="st-row-desc">本机默认工作目录</div>
              </div>
              <button class="btn-sec">编辑</button>
            </div>
          </div>
        </div>

        <div>
          <div class="st-sec-title">外部渠道与事件监听</div>
          <div class="st-rows">
            <div class="st-row">
              <div class="st-row-left">
                <div class="st-row-title">${icon("git-branch", 14)}<span>GitHub Issues / PR</span></div>
                <div class="st-row-desc">owner/RoamBlocks · 监听新反馈与审查评论</div>
              </div>
              <button class="switch" role="switch" aria-checked="true" aria-label="GitHub 监听"></button>
            </div>
            <div class="st-row">
              <div class="st-row-left">
                <div class="st-row-title">${icon("globe", 14)}<span>项目网站反馈入口</span></div>
                <div class="st-row-desc">未接入 · 启用后自动去重并分派给项目 Bot</div>
              </div>
              <button class="switch off" role="switch" aria-checked="false" aria-label="网站反馈入口"></button>
            </div>
            <div class="st-row">
              <div class="st-row-left">
                <div class="st-row-title">${icon("app-window", 14)}<span>桌面系统通知</span></div>
                <div class="st-row-desc">待批事项与审查结果提醒</div>
              </div>
              <button class="switch" role="switch" aria-checked="true" aria-label="桌面系统通知"></button>
            </div>
          </div>
        </div>
      </div>
    </main>
  </div>
</div>`);

// ---------------------------------------------------------------------------
// Screen 17: 边界与异常恢复 · 离线重连、报错与空状态
// ---------------------------------------------------------------------------
const s17 = wrapDoc("边界与异常恢复 · 离线重连、报错与空状态", () => `<div class="app">
  ${renderTopbarChat("proj", true)}
  <div class="body">
    ${renderRail("chat")}
    ${renderSidebar("proj")}
    <main class="canvas" aria-label="离线与错误恢复态">
      <div class="offline-strip" role="status" aria-live="polite">
        <span style="display:inline-flex;align-items:center;gap:8px"><span class="beacon-warn" aria-hidden="true"></span><span>本机桥接暂时离线（127.0.0.1:4173）· 已保留当前会话与草稿</span></span>
        <button class="btn-sec" style="height:26px">${icon("rotate-ccw", 12)}<span>立即重连</span></button>
      </div>

      <div class="chat-scroll">
        <div class="chat-col">
          <div class="msg-user-wrap">
            <div class="msg-user">跑一遍 Mio 单元测试并把结果汇总给我。</div>
          </div>

          <div class="msg-bot">
            <div class="msg-head">${avatarEng(24)}<strong>RoamBlocks 工程 Bot</strong><span class="tnum">19:38</span></div>
            <div class="msg-body">
              <button class="tool-row" aria-expanded="false">
                ${icon("file-code", 14)}
                <span class="tool-cmd trunc">read_file · scripts/check-bunny.mjs</span>
                <span class="tool-meta tnum">已保留 ${icon("check", 13)}</span>
              </button>

              <div class="tool-block" style="border-color:rgba(224,108,117,0.28)">
                <div class="tool-block-head">
                  ${icon("terminal", 14)}
                  <span class="tool-block-cmd">node scripts/check-bunny.mjs --plugin-check</span>
                  <span class="tool-meta" style="color:var(--dot-err)">已中断</span>
                </div>
                <div class="tool-out">PASS  unit-tests (73/73)
PASS  page-tests (19/19)
WAIT  integration-tests (11/19)...</div>
                <div class="err-foot">
                  <span>桥接连接断开，已完成输出已保留（不会自动无限重试）</span>
                  <button class="btn-sec" style="height:24px;color:var(--ink)">${icon("rotate-ccw", 12)}<span>重试此步骤</span></button>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>

      <div class="composer-dock">
        ${renderComposer({ placeholder: "离线草稿已本地保存，重连后可继续发送…", model: "Claude Sonnet 4", effort: "中", pct: 34 })}
      </div>
    </main>

    <aside class="rpanel" aria-label="会话历史无匹配态">
      ${renderRightTabs("history")}
      <div class="hist-tools">
        <div class="hist-search">
          ${icon("search", 14)}
          <span style="flex:1">deploy-prod</span>
          <button class="icon-btn" style="width:20px;height:20px" aria-label="清空搜索">${icon("x", 12)}</button>
        </div>
      </div>
      <div class="empty-box" role="status">
        ${icon("search", 24)}
        <div class="empty-title">没有匹配的会话记录</div>
        <div class="empty-desc">当前筛选「deploy-prod」下无结果，原有历史会话未受影响。</div>
        <button class="btn-sec" style="margin-top:4px">清空筛选</button>
      </div>
      <div class="onboard-strip">
        <span class="trunc">空工作区引导：尚无项目 Bot 时</span>
        <button class="btn-pri" style="height:26px;padding:0 10px">${icon("plus", 12)}<span>新建项目 Bot</span></button>
      </div>
    </aside>
  </div>
</div>`);

// ---------------------------------------------------------------------------
// Screen 18: 移动端 390px 套页 · 对话、抽屉与折叠看板
// ---------------------------------------------------------------------------
const s18 = wrapDoc("移动端 390px 套页 · 对话、抽屉与折叠看板", () => `<div class="app">
  <header class="topbar">
    <div style="display:flex;align-items:center;gap:10px;padding-left:14px">
      ${icon("smartphone", 15)}
      <span style="font-size:13px;font-weight:600;color:var(--ink)">移动端 390px 响应式套页</span>
      <span style="font-size:12px;color:var(--ink-3)">桌面会话实时同步 · 触控目标 ≥ 44px · 输入字号 16px</span>
    </div>
    <div class="top-right" style="padding-right:6px">
      <span class="tag-pill tnum">390 × 796</span>
    </div>
  </header>

  <main class="kit-stage" aria-label="移动端三联视图">
    <!-- Phone 1: Chat -->
    <div class="phone-col">
      <div class="phone-label">${icon("message-square", 13)}<span>对话与工具流</span></div>
      <div class="phone" aria-label="移动端对话">
        <div class="m-top">
          <button class="m-touch" aria-label="打开侧栏">${icon("sidebar", 18)}</button>
          <div class="m-title">${avatarMio(20)}<span>Mio</span></div>
          <button class="m-touch" aria-label="打开看板">${icon("panel-right", 18)}</button>
        </div>
        <div class="m-body">
          <div class="msg-user-wrap"><div class="msg-user" style="max-width:86%">帮我看下 #12 审查通过没，通过的话发我结论。</div></div>
          <div class="msg-bot">
            <div class="msg-head">${avatarMio(22)}<strong>Mio</strong><span class="tnum">19:32</span></div>
            <div style="display:flex;flex-direction:column;gap:10px">
              <button class="tool-row" style="min-height:44px;background:var(--bg-well);border:1px solid var(--line);padding:0 12px">
                ${icon("shield", 14)}
                <span class="tool-cmd trunc">独立审查 #14 · 通过</span>
                <span class="tool-meta">${icon("chevron-right", 14)}</span>
              </button>
              <p class="prose">已核实：独立审查 #14 全部通过，桌面与手机实测无溢出。现等待你在电脑或手机上点「批准热更新」。</p>
            </div>
          </div>
          <div class="tool-block" style="margin-top:auto">
            <div class="tool-block-head" style="height:40px">
              <span class="beacon-warn" aria-hidden="true"></span>
              <span style="font-size:13px;font-weight:500;color:var(--ink)">热更新待确认</span>
              <span class="tool-meta tnum">v0.3.17</span>
            </div>
            <div style="padding:10px 12px;display:flex;gap:8px">
              <button class="m-btn-sec">稍后</button>
              <button class="m-btn-pri">批准热更新</button>
            </div>
          </div>
        </div>
        <div class="m-composer">
          <div style="display:flex;align-items:center;justify-content:space-between;padding:0 2px">
            <button class="pill-select" style="height:30px"><span>Claude Sonnet 4 · 高</span>${icon("chevron-down", 13)}</button>
            ${contextRing(28)}
          </div>
          <div class="m-input-row">
            <span class="m-input-ph">发消息…</span>
            <button class="m-send" aria-label="发送">${icon("arrow-up", 16, "", "2")}</button>
          </div>
        </div>
      </div>
    </div>

    <!-- Phone 2: Sidebar Drawer (with 2-level 统筹 -> indented workers) -->
    <div class="phone-col">
      <div class="phone-label">${icon("sidebar", 13)}<span>侧栏抽屉（304px）</span></div>
      <div class="phone" aria-label="移动端侧栏抽屉">
        <div class="m-top">
          <button class="m-touch" aria-label="打开侧栏">${icon("sidebar", 18)}</button>
          <div class="m-title">${avatarMio(20)}<span>Mio</span></div>
          <button class="m-touch" aria-label="打开看板">${icon("panel-right", 18)}</button>
        </div>
        <div class="m-drawer-scrim">
          <div class="m-drawer">
            <div class="search-box" style="height:38px;margin:12px 12px 8px">${icon("search", 15)}<span>搜索会话或任务…</span></div>
            <div class="mio-zone" style="padding:2px 8px 10px">
              <button class="mio-entry active" style="min-height:48px">
                ${avatarMio(28)}
                <div class="bot-meta">
                  <div class="bot-name-line"><span class="bot-name">Mio</span><span class="bot-time tnum">刚刚</span></div>
                  <div class="bot-sub trunc">热更新待你确认</div>
                </div>
              </button>
            </div>
            <div class="bots-zone">
              <div class="sec-head" style="padding:10px 14px 4px"><span>项目 Bots</span><button class="icon-btn" style="width:28px;height:28px" aria-label="新建">${icon("plus", 15)}</button></div>
              <div class="bot-list" style="padding:2px 8px">
                <button class="bot-row active-parent" style="width:100%;text-align:left;min-height:48px">
                  ${avatarEng(28)}
                  <div class="bot-meta">
                    <div class="bot-name-line"><span class="bot-name trunc">RoamBlocks 工程 Bot</span><span class="bot-time tnum" style="display:inline-flex;align-items:center;gap:6px"><span class="beacon" aria-hidden="true"></span>2</span></div>
                    <div class="bot-sub trunc">侧栏重构 · 审查中</div>
                  </div>
                </button>
                <div class="sub-sessions">
                  <button class="sub-row" style="height:44px">${icon("git-branch", 13)}<span class="trunc">统筹</span></button>
                  <div class="sub-workers">
                    <button class="sub-row" style="height:44px"><span class="spin-ring" aria-hidden="true"></span><span class="trunc">开发 · 侧栏重构</span></button>
                    <button class="sub-row" style="height:44px"><span class="beacon-warn" aria-hidden="true"></span><span class="trunc">独立审查 · #14</span></button>
                  </div>
                </div>
              </div>
            </div>
            <div class="m-nav-bar" aria-label="底部导航">
              <button class="m-nav-item active">${icon("message-square", 16)}<span>对话</span></button>
              <button class="m-nav-item">${icon("kanban", 16)}<span>看板</span></button>
              <button class="m-nav-item">${icon("clock", 16)}<span>定时</span></button>
              <button class="m-nav-item">${icon("brain", 16)}<span>记忆</span></button>
              <button class="m-nav-item">${icon("settings", 16)}<span>设置</span></button>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Phone 3: Task Detail & Fold -->
    <div class="phone-col">
      <div class="phone-label">${icon("kanban", 13)}<span>任务详情与 72px 渐隐折叠</span></div>
      <div class="phone" aria-label="移动端任务详情">
        <div class="m-top">
          <button class="m-touch" aria-label="返回看板">${icon("arrow-left", 18)}</button>
          <div class="m-title tnum">#12 任务详情</div>
          <button class="m-touch" aria-label="更多">${icon("more-horizontal", 18)}</button>
        </div>
        <div class="m-body" style="gap:12px">
          <div>
            <div style="font-size:15px;font-weight:600;color:var(--ink)">侧栏与看板去杂乱</div>
            <div style="display:flex;align-items:center;gap:8px;margin-top:4px;font-size:12px;color:var(--ink-2)">
              <span class="spin-ring" aria-hidden="true"></span><span class="live-shimmer">进行中 · 第 2 轮</span><span>·</span><span>RoamBlocks 工程 Bot</span>
            </div>
          </div>

          <div style="border-top:1px solid var(--line);padding-top:10px">
            <div style="font-size:12px;font-weight:500;color:var(--ink-3);margin-bottom:6px">验收说明</div>
            <div class="fold-mask" style="max-height:256px;font-size:13px;line-height:1.65;color:#D4D4D8">
              1. 物理隔离 Mio 与项目 Bots，执行会话缩进挂在统筹下方。<br/>
              2. 遵循 Tone UI v1.3 90/9/1 无框层级，清理嵌套边框卡片。<br/>
              3. 长按或右键项目 Bot 直接打开 Bot 设置，不占用顶栏。<br/>
              4. 长输出与长说明使用 72px 渐隐折叠，确保手机端下一区块开头始终可见，不截断关键验收条件与费用限额。<br/>
              5. 独立审查通过后由站长手动确认热更新，自动保留上一版快照。
            </div>
            <button class="fold-btn" style="height:44px;border-bottom:1px solid var(--line)" aria-expanded="false">${icon("chevron-down", 14)}<span>展开全部说明</span></button>
          </div>

          <div>
            <div style="font-size:12px;font-weight:500;color:var(--ink-3);margin-bottom:8px">活动记录</div>
            <div class="tl-item">
              ${avatarEng(20)}
              <div class="tl-main">
                <div class="tl-meta"><strong>RoamBlocks 工程 Bot</strong><span class="tnum">19:31</span></div>
                <div class="tl-text">第 2 轮补证已提交，等待验收。</div>
              </div>
            </div>
          </div>
        </div>
        <div class="m-action-bar">
          <button class="m-btn-sec">退回修改</button>
          <button class="m-btn-pri">验收结案</button>
        </div>
      </div>
    </div>
  </main>
</div>`);

const files = {
  "10-Workspace-Files-Diff.html": s10,
  "11-Task-Detail-Timeline.html": s11,
  "12-Bot-Create-Edit.html": s12,
  "13-Memory-Center.html": s13,
  "14-Updates-Approvals.html": s14,
  "15-Settings-Providers-Budget.html": s15,
  "16-Settings-Nodes-Channels.html": s16,
  "17-Empty-Error-Recovery.html": s17,
  "18-Mobile-Responsive-Kit.html": s18,
};

for (const [name, content] of Object.entries(files)) {
  if (/lmy414|大肥鱼|大肥龙|magpie|三视库|千小妹|Mirror/i.test(content)) {
    throw new Error(`Privacy check failed in ${name}`);
  }
  if (content.includes("主聊天")) {
    throw new Error(`Redundant label "主聊天" found in ${name}`);
  }
  const bytes = Buffer.byteLength(content, "utf8");
  if (bytes >= 45056) {
    throw new Error(`File ${name} exceeds 44 KB (${bytes} bytes)`);
  }
  const p = path.join(OUT, name);
  fs.writeFileSync(p, content, "utf8");
  console.log(`Wrote ${name}: ${bytes} bytes`);
}
