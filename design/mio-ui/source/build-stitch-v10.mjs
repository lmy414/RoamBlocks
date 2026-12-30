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
// Bespoke warm everyday partner avatars (unified across all screens)
const AVATAR_DEFS = {
  eng: `<symbol id="av-eng" viewBox="0 0 32 32"><rect width="32" height="32" rx="16" fill="#182730"/><rect x="8.5" y="10.5" width="15" height="13.5" rx="6.5" fill="#DCE8EE"/><path d="M12 9.2H20" stroke="#7FA8BA" stroke-width="2" stroke-linecap="round"/><rect x="10.2" y="13.3" width="5.2" height="4.4" rx="2.2" fill="#182730"/><rect x="16.6" y="13.3" width="5.2" height="4.4" rx="2.2" fill="#182730"/><path d="M15.4 15.5H16.6" stroke="#182730" stroke-width="1.5"/><circle cx="12.8" cy="15.5" r="1.05" fill="#89C2D9"/><circle cx="19.2" cy="15.5" r="1.05" fill="#89C2D9"/><path d="M14 20.1C15.1 20.9 16.9 20.9 18 20.1" stroke="#315263" stroke-width="1.5" stroke-linecap="round" fill="none"/></symbol>`,
};
function avatarMio(size = 24) {
  return `<span class="mio-av" style="width:${size}px;height:${size}px" aria-hidden="true"></span>`;
}
function avatarEng(size = 24) {
  usedAvatars.add("eng");
  return `<svg width="${size}" height="${size}" viewBox="0 0 32 32" aria-hidden="true" style="flex-shrink:0;border-radius:999px;display:block"><use href="#av-eng"/></svg>`;
}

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
button:focus-visible, input:focus-visible, select:focus-visible, a:focus-visible, [tabindex]:focus-visible {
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

.tabs {
  display: flex;
  align-items: center;
  gap: 2px;
  flex: 1;
  min-width: 0;
  overflow: hidden;
  padding: 0 4px;
}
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
  transition: background-color 140ms ease, color 140ms ease;
}
.mio-home-tab:hover { background: var(--bg-hover); color: var(--ink); }
.mio-home-tab.active { background: var(--bg-elevated); color: var(--ink); }
.tab-sep {
  width: 1px;
  height: 16px;
  background: var(--line-strong);
  margin: 0 6px;
  flex-shrink: 0;
}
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
  transition: background-color 140ms ease, color 140ms ease;
}
.tab:hover { background: var(--bg-hover); color: var(--ink); }
.tab.active { background: var(--bg-elevated); color: var(--ink); }
.tab-close { opacity: 0.45; display: inline-flex; margin-left: 2px; }
.tab:hover .tab-close, .tab.active .tab-close { opacity: 0.75; }
.top-right { display: flex; align-items: center; gap: 4px; flex-shrink: 0; }
.win-dot { width: 26px; height: 24px; display: inline-flex; align-items: center; justify-content: center; color: var(--ink-3); font-size: 12px; }

/* Body Grid */
.body {
  display: grid;
  grid-template-columns: 48px 240px minmax(0, 1fr) 420px;
  min-height: 0;
  min-width: 0;
  overflow: hidden;
}
.body.browser-wide { grid-template-columns: 48px 240px minmax(0, 1fr) 460px; }
.body.settings-mode { grid-template-columns: 48px 220px minmax(0, 1fr); }
.body.focus-mode { grid-template-columns: 48px 240px minmax(0, 1fr); }
.body.sched-mode { grid-template-columns: 48px 220px minmax(0, 1fr) 360px; }

/* Far-left Rail */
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
  transition: background-color 140ms ease, color 140ms ease;
}
.rail-btn:hover { background: var(--bg-hover); color: var(--ink-2); }
.rail-btn.active { background: var(--bg-active); color: var(--ink); }
.rail-dot {
  position: absolute;
  top: 7px;
  right: 7px;
  width: 5px;
  height: 5px;
  border-radius: 999px;
  background: var(--dot-live);
}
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

/* Left Bots Sidebar */
.sidebar {
  background: var(--bg-panel);
  border-right: 1px solid var(--line);
  display: flex;
  flex-direction: column;
  min-height: 0;
  min-width: 0;
}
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
.mio-zone {
  padding: 2px 6px 10px;
  border-bottom: 1px solid var(--line);
  margin-bottom: 4px;
  flex-shrink: 0;
}
.mio-entry {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 8px 8px;
  border-radius: 7px;
  color: var(--ink-2);
  text-align: left;
  transition: background-color 140ms ease;
}
.mio-entry:hover { background: var(--bg-hover); color: var(--ink); }
.mio-entry.active { background: var(--bg-active); color: var(--ink); }
.bots-zone { flex: 1; min-height: 0; display: flex; flex-direction: column; }
.bot-row.active { background: var(--bg-active); color: var(--ink); }
.sec-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 8px 12px 4px;
  font-size: 12px;
  font-weight: 500;
  color: var(--ink-3);
}
.bot-list { flex: 1; min-height: 0; overflow-y: auto; padding: 2px 6px; }
.bot-row {
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 7px 8px;
  border-radius: 7px;
  color: var(--ink-2);
  transition: background-color 140ms ease;
}
.bot-row:hover { background: var(--bg-hover); }
.bot-row.active-parent { color: var(--ink); }
.bot-meta { flex: 1; min-width: 0; }
.bot-name-line { display: flex; align-items: center; justify-content: space-between; gap: 6px; }
.bot-name { font-size: 13px; font-weight: 500; color: var(--ink); }
.bot-time { font-size: 12px; color: var(--ink-3); flex-shrink: 0; }
.bot-sub { font-size: 12px; color: var(--ink-3); margin-top: 1px; }

.sub-sessions { margin: 2px 0 6px 18px; padding-left: 9px; border-left: 1px solid var(--line); display: flex; flex-direction: column; gap: 1px; }
.sub-workers { margin: 1px 0 4px 12px; padding-left: 9px; border-left: 1px solid var(--line); display: flex; flex-direction: column; gap: 1px; }
.sub-row {
  display: flex;
  align-items: center;
  gap: 7px;
  height: 30px;
  padding: 0 8px;
  border-radius: 6px;
  font-size: 12px;
  color: var(--ink-2);
  min-width: 0;
  width: 100%;
  text-align: left;
}
.sub-row:hover { background: var(--bg-hover); color: var(--ink); }
.sub-row.active { background: var(--bg-active); color: var(--ink); font-weight: 500; }
.sdot { width: 5px; height: 5px; border-radius: 999px; flex-shrink: 0; background: var(--ink-3); }
.sdot.live { background: var(--dot-live); }
.sdot.ok { background: var(--dot-ok); }
.sdot.warn { background: var(--dot-warn); }
.sidebar-foot {
  border-top: 1px solid var(--line);
  padding: 8px 10px;
}
.foot-btn {
  width: 100%;
  height: 32px;
  padding: 0 8px;
  border-radius: 6px;
  display: flex;
  align-items: center;
  gap: 7px;
  font-size: 12px;
  color: var(--ink-2);
}
.foot-btn:hover { background: var(--bg-hover); color: var(--ink); }

/* Center Canvas */
.canvas {
  background: var(--bg-canvas);
  display: flex;
  flex-direction: column;
  min-height: 0;
  min-width: 0;
  position: relative;
}
.ctx-strip {
  display: flex;
  align-items: center;
  justify-content: space-between;
  height: 36px;
  padding: 0 24px;
  border-bottom: 1px solid var(--line);
  font-size: 12px;
  color: var(--ink-2);
  flex-shrink: 0;
}
.ctx-strip-left { display: flex; align-items: center; gap: 8px; min-width: 0; }
.ctx-link { display: inline-flex; align-items: center; gap: 4px; color: var(--ink-2); }
.ctx-link:hover { color: var(--ink); }

.chat-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 20px 28px 12px;
  display: flex;
  flex-direction: column;
  gap: 18px;
}
.chat-col {
  width: 100%;
  max-width: 680px;
  margin: 0 auto;
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.msg-user-wrap { display: flex; justify-content: flex-end; }
.msg-user {
  max-width: 78%;
  background: var(--bg-elevated);
  color: var(--ink);
  padding: 10px 14px;
  border-radius: 12px;
  font-size: 13px;
  line-height: 1.55;
}

.msg-bot { display: flex; flex-direction: column; gap: 10px; }
.msg-head { display: flex; align-items: center; gap: 8px; font-size: 12px; color: var(--ink-3); }
.msg-head strong { font-weight: 500; color: var(--ink); font-size: 13px; }
.msg-body { padding-left: 32px; display: flex; flex-direction: column; gap: 10px; }
.prose { font-size: 13px; line-height: 1.65; color: #E4E4E7; }
.prose code {
  font-family: var(--mono);
  font-size: 12px;
  background: rgba(255,255,255,0.06);
  padding: 1px 5px;
  border-radius: 4px;
  color: var(--ink);
}

/* Tool Calls — flat, quiet, zero nested box slop */
.step-link {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  color: var(--ink-3);
  width: fit-content;
}
.step-link:hover { color: var(--ink-2); }

.tool-row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 30px;
  padding: 4px 8px;
  border-radius: 6px;
  background: transparent;
  color: var(--ink-2);
  font-size: 12px;
  transition: background-color 140ms ease;
}
.tool-row:hover { background: var(--bg-hover); color: var(--ink); }
.tool-cmd { font-family: var(--mono); font-size: 12px; color: var(--ink-2); }
.tool-meta { margin-left: auto; color: var(--ink-3); font-size: 12px; display: inline-flex; align-items: center; gap: 6px; flex-shrink: 0; }

.tool-block {
  border-radius: 8px;
  background: var(--bg-well);
  border: 1px solid var(--line);
  overflow: hidden;
}
.tool-block-head {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 34px;
  padding: 0 12px;
  border-bottom: 1px solid var(--line);
  font-size: 12px;
  color: var(--ink-2);
}
.tool-block-cmd { font-family: var(--mono); font-size: 12px; color: var(--ink); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.tool-out {
  font-family: var(--mono);
  font-size: 12px;
  line-height: 1.65;
  padding: 10px 12px 4px;
  color: var(--ink-2);
  white-space: pre;
  overflow-x: auto;
}
/* Show more: fold with 72px mask fade */
.fold-mask {
  position: relative;
  overflow: hidden;
  -webkit-mask-image: linear-gradient(to bottom, #000 calc(100% - 72px), transparent 100%);
  mask-image: linear-gradient(to bottom, #000 calc(100% - 72px), transparent 100%);
}
.fold-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  width: 100%;
  height: 32px;
  font-size: 12px;
  font-weight: 500;
  color: var(--ink-2);
  border-top: 1px solid var(--line);
  transition: background-color 140ms ease, color 140ms ease;
}
.fold-btn:hover { background: var(--bg-hover); color: var(--ink); }
.fold-btn-plain {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 4px 0;
  font-size: 12px;
  font-weight: 500;
  color: var(--ink-2);
  width: fit-content;
}
.fold-btn-plain:hover { color: var(--ink); }

.diff-line { display: block; padding: 1px 12px; font-family: var(--mono); font-size: 12px; line-height: 1.6; white-space: pre; }
.diff-ctx { color: var(--ink-3); }
.diff-del { background: rgba(239, 68, 68, 0.08); color: #E5A0A0; }
.diff-add { background: rgba(82, 196, 138, 0.08); color: #9EDBB9; }

.compact-rule {
  display: flex;
  align-items: center;
  gap: 10px;
  color: var(--ink-3);
  font-size: 12px;
  padding: 2px 0;
}
.compact-rule::before, .compact-rule::after {
  content: "";
  flex: 1;
  height: 1px;
  background: var(--line);
}

.coord-line {
  display: flex;
  align-items: center;
  gap: 7px;
  font-size: 12px;
  color: var(--ink-2);
  padding: 2px 0;
}
.coord-line:hover { color: var(--ink); }

.msg-actions { display: flex; align-items: center; gap: 4px; color: var(--ink-3); margin-top: 2px; }

/* Composer Area */
.composer-dock {
  padding: 8px 28px 16px;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}
.floating-pill {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  height: 28px;
  padding: 0 12px;
  border-radius: 999px;
  background: var(--bg-elevated);
  border: 1px solid var(--line-strong);
  font-size: 12px;
  color: var(--ink-2);
}
.undo-toast {
  width: 100%;
  max-width: 680px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  height: 36px;
  padding: 0 12px;
  border-radius: 8px;
  background: var(--bg-elevated);
  border: 1px solid var(--line-strong);
  font-size: 12px;
  color: var(--ink);
}
.undo-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 24px;
  padding: 0 9px;
  border-radius: 5px;
  font-size: 12px;
  font-weight: 500;
  color: var(--ink);
  background: rgba(255,255,255,0.08);
}
.undo-btn:hover { background: rgba(255,255,255,0.14); }

.composer {
  width: 100%;
  max-width: 680px;
  background: var(--bg-elevated);
  border: 1px solid var(--line-strong);
  border-radius: 12px;
  padding: 12px 12px 8px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.composer-input {
  width: 100%;
  min-height: 24px;
  font-size: 13px;
  color: var(--ink-3);
  padding: 0 4px;
}
.composer-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.composer-tools { display: flex; align-items: center; gap: 4px; }
.pill-select {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 28px;
  padding: 0 8px;
  border-radius: 6px;
  font-size: 12px;
  color: var(--ink-2);
}
.pill-select:hover { background: var(--bg-hover); color: var(--ink); }
.ctx-ring { display: inline-flex; align-items: center; gap: 5px; font-size: 12px; color: var(--ink-3); padding: 0 6px; }
.send-btn {
  width: 28px;
  height: 28px;
  border-radius: 999px;
  background: var(--accent);
  color: var(--accent-ink);
  display: inline-flex;
  align-items: center;
  justify-content: center;
}
.stop-btn {
  width: 28px;
  height: 28px;
  border-radius: 999px;
  background: rgba(255,255,255,0.12);
  color: var(--ink);
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

/* Right Bot Panel */
.rpanel {
  background: var(--bg-panel);
  border-left: 1px solid var(--line);
  display: flex;
  flex-direction: column;
  min-height: 0;
  min-width: 0;
}
.rp-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  height: 44px;
  padding: 0 12px;
  border-bottom: 1px solid var(--line);
  gap: 6px;
  flex-shrink: 0;
}
.rp-tabs { display: flex; align-items: center; gap: 2px; min-width: 0; }
.rp-tab {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 28px;
  padding: 0 8px;
  border-radius: 6px;
  font-size: 12px;
  font-weight: 500;
  color: var(--ink-3);
  white-space: nowrap;
}
.rp-tab:hover { background: var(--bg-hover); color: var(--ink-2); }
.rp-tab.active { background: var(--bg-active); color: var(--ink); }
.rp-body { flex: 1; min-height: 0; overflow-y: auto; padding: 16px 18px; display: flex; flex-direction: column; gap: 16px; }
.rp-foot { border-top: 1px solid var(--line); padding: 10px 14px; flex-shrink: 0; }

/* Frameless Document Task Board (Orca style) */
.back-crumb { display: inline-flex; align-items: center; gap: 5px; font-size: 12px; color: var(--ink-3); width: fit-content; }
.task-title { font-size: 15px; font-weight: 600; color: var(--ink); letter-spacing: -0.01em; line-height: 1.4; }
.task-id { color: var(--ink-3); font-weight: 500; margin-right: 4px; }
.task-status-row { display: flex; align-items: center; gap: 8px; font-size: 12px; color: var(--ink-2); margin-top: 6px; }
.session-link-row {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 34px;
  padding: 0 10px;
  border-radius: 7px;
  background: rgba(255,255,255,0.035);
  font-size: 12px;
  color: var(--ink);
}
.kv-table { display: flex; flex-direction: column; gap: 12px; padding-top: 4px; border-top: 1px solid var(--line); }
.kv-row { display: grid; grid-template-columns: 72px minmax(0, 1fr); gap: 10px; align-items: start; font-size: 12px; }
.kv-k { color: var(--ink-3); padding-top: 1px; }
.kv-v { color: #D4D4D8; line-height: 1.55; }
.kv-owner { display: inline-flex; align-items: center; gap: 6px; color: var(--ink); font-weight: 500; }

.timeline { display: flex; flex-direction: column; gap: 14px; padding-top: 14px; border-top: 1px solid var(--line); }
.timeline-head { font-size: 12px; font-weight: 500; color: var(--ink-3); }
.tl-item { display: flex; gap: 10px; align-items: flex-start; }
.tl-main { flex: 1; min-width: 0; }
.tl-meta { display: flex; align-items: center; justify-content: space-between; gap: 8px; font-size: 12px; color: var(--ink-3); }
.tl-meta strong { color: var(--ink); font-weight: 500; }
.tl-text { font-size: 12px; color: var(--ink-2); margin-top: 2px; line-height: 1.5; }

.note-input {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 36px;
  padding: 0 10px;
  border-radius: 8px;
  background: var(--bg-elevated);
  border: 1px solid var(--line);
  font-size: 12px;
  color: var(--ink-3);
}

/* Segmented Control */
.seg {
  display: inline-flex;
  padding: 2px;
  border-radius: 7px;
  background: rgba(255,255,255,0.04);
}
.seg-btn {
  height: 24px;
  padding: 0 10px;
  border-radius: 5px;
  font-size: 12px;
  font-weight: 500;
  color: var(--ink-3);
}
.seg-btn.active { background: var(--bg-elevated); color: var(--ink); }

/* History List + Fixed Bottom Pagination (Pages) */
.hist-tools { padding: 12px 14px 10px; display: flex; flex-direction: column; gap: 10px; border-bottom: 1px solid var(--line); flex-shrink: 0; }
.hist-head-row { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.hist-search {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 32px;
  padding: 0 10px;
  border-radius: 7px;
  background: rgba(255,255,255,0.035);
  color: var(--ink-3);
  font-size: 12px;
}
.hist-list { flex: 1; min-height: 0; overflow-y: auto; }
.hist-row {
  padding: 12px 14px;
  border-bottom: 1px solid var(--line);
  display: flex;
  flex-direction: column;
  gap: 4px;
  transition: background-color 140ms ease;
}
.hist-row:hover { background: var(--bg-hover); }
.hist-row.active { background: rgba(255,255,255,0.04); }
.hist-title-line { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
.hist-title { font-size: 13px; font-weight: 500; color: var(--ink); }
.hist-time { font-size: 12px; color: var(--ink-3); flex-shrink: 0; }
.hist-desc { font-size: 12px; color: var(--ink-3); }
.pager {
  height: 42px;
  border-top: 1px solid var(--line);
  background: var(--bg-panel);
  padding: 0 12px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-shrink: 0;
}
.pager-info { font-size: 12px; color: var(--ink-3); }
.pager-slots { display: flex; align-items: center; gap: 2px; }
.pg-btn {
  width: 26px;
  height: 26px;
  border-radius: 6px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 12px;
  color: var(--ink-2);
  font-variant-numeric: tabular-nums;
}
.pg-btn:hover:not(:disabled) { background: var(--bg-hover); color: var(--ink); }
.pg-btn.current { background: var(--ink); color: var(--bg-chrome); font-weight: 600; }
.pg-btn:disabled { opacity: 0.3; cursor: default; }
.pg-ellipsis { width: 20px; text-align: center; font-size: 12px; color: var(--ink-3); }

/* Built-in Browser Panel */
.br-bar {
  display: flex;
  align-items: center;
  gap: 4px;
  height: 40px;
  padding: 0 10px;
  border-bottom: 1px solid var(--line);
  flex-shrink: 0;
}
.url-pill {
  flex: 1;
  min-width: 0;
  height: 26px;
  padding: 0 10px;
  border-radius: 6px;
  background: rgba(255,255,255,0.04);
  display: flex;
  align-items: center;
  gap: 6px;
  font-family: var(--mono);
  font-size: 12px;
  color: var(--ink-2);
}
.br-viewport {
  flex: 1;
  min-height: 0;
  background: #141417;
  padding: 16px;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.br-page {
  flex: 1;
  min-height: 0;
  border-radius: 8px;
  background: #19191D;
  border: 1px solid var(--line);
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.br-page-nav {
  height: 36px;
  padding: 0 14px;
  border-bottom: 1px solid var(--line);
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 12px;
  color: var(--ink-2);
}
.br-page-body { flex: 1; padding: 18px; display: flex; flex-direction: column; gap: 14px; overflow: hidden; }
.br-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 10px 0;
  border-bottom: 1px solid var(--line);
  font-size: 12px;
}
.br-status-bar {
  height: 32px;
  padding: 0 12px;
  border-top: 1px solid var(--line);
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 12px;
  color: var(--ink-3);
  flex-shrink: 0;
}
.kbd-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--ink-2);
  font-size: 12px;
}
.kbd-chip:hover { color: var(--ink); }

/* Settings Center (Full-page, NO chat tabs, frameless rows) */
.settings-nav {
  background: var(--bg-panel);
  border-right: 1px solid var(--line);
  padding: 16px 10px;
  display: flex;
  flex-direction: column;
  gap: 20px;
  overflow-y: auto;
}
.sn-group { display: flex; flex-direction: column; gap: 2px; }
.sn-label { padding: 0 10px 4px; font-size: 12px; font-weight: 500; color: var(--ink-3); }
.sn-item {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 32px;
  padding: 0 10px;
  border-radius: 6px;
  font-size: 13px;
  color: var(--ink-2);
  text-align: left;
}
.sn-item:hover { background: var(--bg-hover); color: var(--ink); }
.sn-item.active { background: var(--bg-active); color: var(--ink); font-weight: 500; }

.settings-main {
  background: var(--bg-canvas);
  overflow-y: auto;
  padding: 36px 40px 160px;
  min-height: 0;
}
.settings-inner { max-width: 720px; margin: 0 auto; display: flex; flex-direction: column; gap: 24px; }
.st-head { display: flex; align-items: flex-end; justify-content: space-between; gap: 16px; padding-bottom: 18px; border-bottom: 1px solid var(--line); }
.st-title { font-size: 20px; font-weight: 600; letter-spacing: -0.02em; color: var(--ink); }
.st-sub { font-size: 13px; color: var(--ink-3); margin-top: 4px; }
.st-rows { display: flex; flex-direction: column; }
.st-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 24px;
  padding: 18px 0;
  border-bottom: 1px solid var(--line);
}
.st-row-left { min-width: 0; }
.st-row-title { font-size: 14px; font-weight: 500; color: var(--ink); display: flex; align-items: center; gap: 8px; }
.st-row-desc { font-size: 12px; color: var(--ink-3); margin-top: 3px; }
.st-controls { display: flex; align-items: center; gap: 8px; flex-shrink: 0; }
.st-select {
  display: inline-flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  height: 32px;
  padding: 0 10px;
  border-radius: 7px;
  background: var(--bg-elevated);
  border: 1px solid var(--line-strong);
  font-size: 12px;
  color: var(--ink);
  min-width: 136px;
}
.st-select.sm { min-width: 82px; }
.switch {
  width: 34px;
  height: 20px;
  border-radius: 999px;
  background: var(--ink);
  padding: 2px;
  display: flex;
  justify-content: flex-end;
  align-items: center;
}
.switch::after { content: ""; width: 16px; height: 16px; border-radius: 999px; background: var(--bg-chrome); }
.st-foot { display: flex; align-items: center; justify-content: space-between; padding-top: 12px; position: relative; }
.danger-ghost {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 32px;
  padding: 0 10px;
  border-radius: 7px;
  font-size: 12px;
  color: var(--ink-2);
}
.danger-ghost:hover { background: var(--bg-hover); color: var(--ink); }
.pop-confirm {
  position: absolute;
  left: 0;
  top: 46px;
  width: 268px;
  padding: 14px;
  border-radius: 10px;
  background: #1C1C20;
  border: 1px solid var(--line-strong);
  box-shadow: 0 14px 36px rgba(0,0,0,0.45);
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.pop-title { font-size: 13px; font-weight: 500; color: var(--ink); }
.pop-desc { font-size: 12px; color: var(--ink-3); }
.pop-actions { display: flex; justify-content: flex-end; gap: 6px; margin-top: 2px; }
.btn-sec { height: 28px; padding: 0 10px; border-radius: 6px; font-size: 12px; color: var(--ink-2); background: rgba(255,255,255,0.06); }
.btn-sec:hover { background: rgba(255,255,255,0.10); color: var(--ink); }
.btn-pri { height: 28px; padding: 0 10px; border-radius: 6px; font-size: 12px; font-weight: 500; background: var(--ink); color: var(--bg-chrome); }
.btn-pri:hover { opacity: 0.9; }
.switch.off { background: rgba(255,255,255,0.14); justify-content: flex-start; }

/* Approval Well (03) */
.approval-well {
  border-radius: 10px;
  background: var(--bg-well);
  border: 1px solid var(--line-strong);
  padding: 16px 18px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.ap-head { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
.ap-title { display: inline-flex; align-items: center; gap: 8px; font-size: 14px; font-weight: 600; color: var(--ink); }
.ap-tag { display: inline-flex; align-items: center; gap: 6px; font-size: 12px; color: var(--dot-warn); font-weight: 500; }
.ap-kv { display: flex; flex-direction: column; gap: 6px; padding-top: 10px; border-top: 1px solid var(--line); font-size: 12px; }
.ap-line { display: grid; grid-template-columns: 76px minmax(0, 1fr); gap: 10px; align-items: baseline; }
.ap-k { color: var(--ink-3); }
.ap-v { color: var(--ink-2); }
.ap-v code { font-family: var(--mono); font-size: 12px; color: var(--ink); }
.ap-foot { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding-top: 10px; border-top: 1px solid var(--line); }
.ap-hint { font-size: 12px; color: var(--ink-3); }
.ap-actions { display: flex; align-items: center; gap: 8px; flex-shrink: 0; }

/* Frameless Global Board & Schedule List (04 / 06) */
.page-main {
  background: var(--bg-canvas);
  display: flex;
  flex-direction: column;
  min-height: 0;
  min-width: 0;
}
.page-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 22px 28px 16px;
  border-bottom: 1px solid var(--line);
  flex-shrink: 0;
}
.page-title-wrap { display: flex; align-items: baseline; gap: 10px; min-width: 0; }
.page-title { font-size: 18px; font-weight: 600; letter-spacing: -0.02em; color: var(--ink); }
.page-count { font-size: 12px; color: var(--ink-3); }
.page-actions { display: flex; align-items: center; gap: 10px; flex-shrink: 0; }
.kb-scroll { flex: 1; min-height: 0; overflow-y: auto; padding: 0 28px 20px; }
.kb-wrap { max-width: 980px; margin: 0 auto; display: flex; flex-direction: column; }
.kb-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 18px 8px 8px;
  border-bottom: 1px solid var(--line);
  font-size: 12px;
  font-weight: 500;
  color: var(--ink-3);
}
.kb-head-l { display: inline-flex; align-items: center; gap: 7px; }
.kb-row {
  display: grid;
  grid-template-columns: 44px minmax(0, 1fr) 172px 152px 54px;
  gap: 12px;
  align-items: center;
  min-height: 46px;
  padding: 8px 8px;
  border-bottom: 1px solid var(--line);
  font-size: 13px;
  color: var(--ink);
  transition: background-color 140ms ease;
}
.kb-row:hover { background: var(--bg-hover); }
.kb-id { font-size: 12px; color: var(--ink-3); }
.kb-title { display: flex; align-items: center; gap: 8px; min-width: 0; font-weight: 500; }
.kb-owner { display: inline-flex; align-items: center; gap: 6px; font-size: 12px; color: var(--ink-2); min-width: 0; }
.kb-sess {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  color: var(--ink-3);
  height: 26px;
  padding: 0 8px;
  border-radius: 6px;
  max-width: 100%;
  min-width: 0;
}
.kb-sess:hover { background: var(--bg-hover); color: var(--ink); }
.kb-time { font-size: 12px; color: var(--ink-3); text-align: right; }

/* Schedule & Memory (06) */
.sch-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 15px 4px;
  border-bottom: 1px solid var(--line);
}
.sch-left { min-width: 0; display: flex; flex-direction: column; gap: 4px; }
.sch-title { font-size: 14px; font-weight: 500; color: var(--ink); display: flex; align-items: center; gap: 8px; }
.sch-meta { display: flex; align-items: center; gap: 10px; font-size: 12px; color: var(--ink-3); }
.sch-cron { font-family: var(--mono); font-size: 12px; color: var(--ink-2); }
.sch-right { display: flex; align-items: center; gap: 12px; flex-shrink: 0; }
.run-row {
  display: grid;
  grid-template-columns: 12px minmax(0, 1fr) 128px 72px;
  gap: 10px;
  align-items: center;
  padding: 11px 4px;
  border-bottom: 1px solid var(--line);
  font-size: 12px;
}
.run-name { color: var(--ink-2); font-weight: 500; }
.run-note { color: var(--ink-3); text-align: right; }
.run-time { color: var(--ink-3); text-align: right; }
.mem-list { flex: 1; min-height: 0; overflow-y: auto; padding: 6px 16px 14px; }
.mem-item { padding: 13px 0; border-bottom: 1px solid var(--line); display: flex; flex-direction: column; gap: 4px; }
.mem-t { font-size: 13px; font-weight: 500; color: var(--ink); }
.mem-d { font-size: 12px; color: var(--ink-3); line-height: 1.5; }
.mem-foot { display: flex; align-items: center; justify-content: space-between; font-size: 12px; color: var(--ink-3); margin-top: 2px; }

/* Command Palette & Non-blocking Update Toast (08) */
.overlay-scrim {
  position: absolute;
  inset: 0;
  background: rgba(0, 0, 0, 0.56);
  display: flex;
  align-items: flex-start;
  justify-content: center;
  padding-top: 112px;
  z-index: 20;
}
.cmd-palette {
  width: 560px;
  max-width: calc(100vw - 32px);
  border-radius: 12px;
  background: #16161A;
  border: 1px solid var(--line-strong);
  box-shadow: 0 24px 64px rgba(0, 0, 0, 0.58);
  overflow: hidden;
  display: flex;
  flex-direction: column;
}
.cmd-search {
  display: flex;
  align-items: center;
  gap: 10px;
  height: 48px;
  padding: 0 16px;
  border-bottom: 1px solid var(--line);
  font-size: 14px;
  color: var(--ink-3);
}
.cmd-kbd {
  font-family: var(--font);
  font-size: 12px;
  color: var(--ink-3);
  padding: 1px 6px;
  border-radius: 4px;
  background: rgba(255,255,255,0.06);
  margin-left: auto;
}
.cmd-body { padding: 8px; display: flex; flex-direction: column; gap: 6px; }
.cmd-group-label { padding: 6px 10px 2px; font-size: 12px; font-weight: 500; color: var(--ink-3); }
.cmd-item {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 10px;
  height: 36px;
  padding: 0 10px;
  border-radius: 7px;
  font-size: 13px;
  color: var(--ink-2);
  text-align: left;
}
.cmd-item:hover { background: var(--bg-hover); color: var(--ink); }
.cmd-item.active { background: var(--bg-active); color: var(--ink); }
.cmd-item-meta { margin-left: auto; font-size: 12px; color: var(--ink-3); }
.cmd-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  height: 34px;
  padding: 0 14px;
  border-top: 1px solid var(--line);
  font-size: 12px;
  color: var(--ink-3);
}
.update-toast {
  position: absolute;
  right: 20px;
  bottom: 20px;
  z-index: 30;
  display: flex;
  align-items: center;
  gap: 12px;
  height: 44px;
  padding: 0 12px 0 14px;
  border-radius: 10px;
  background: #1C1C20;
  border: 1px solid var(--line-strong);
  box-shadow: 0 12px 32px rgba(0, 0, 0, 0.45);
  font-size: 12px;
  color: var(--ink);
}
.update-toast-sub { color: var(--ink-3); }

/* Secure Independent PTY Terminal (09) */
.term-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  height: 40px;
  padding: 0 10px 0 12px;
  border-bottom: 1px solid var(--line);
  flex-shrink: 0;
}
.term-host { display: inline-flex; align-items: center; gap: 7px; font-size: 12px; font-weight: 500; color: var(--ink); min-width: 0; }
.term-tools { display: flex; align-items: center; gap: 2px; flex-shrink: 0; }
.term-notice {
  display: flex;
  align-items: center;
  gap: 7px;
  height: 32px;
  padding: 0 12px;
  background: rgba(255,255,255,0.025);
  border-bottom: 1px solid var(--line);
  font-size: 12px;
  color: var(--ink-2);
  flex-shrink: 0;
}
.term-screen {
  flex: 1;
  min-height: 0;
  background: #0A0A0B;
  padding: 16px 14px;
  font-family: var(--mono);
  font-size: 12px;
  line-height: 1.72;
  color: #D4D4D8;
  overflow: auto;
  white-space: pre;
}
.t-dim { color: #71717A; }
.t-ok { color: #52C48A; }
.t-acc { color: #60A5FA; }
.t-hi { color: #F4F4F5; font-weight: 500; }
.term-cursor {
  display: inline-block;
  width: 7px;
  height: 14px;
  background: var(--ink);
  vertical-align: -2px;
  margin-left: 2px;
}

/* Responsive fallbacks & reduced motion */
@media (max-width: 1180px) {
  .body, .body.browser-wide, .body.sched-mode { grid-template-columns: 48px 220px minmax(0, 1fr); }
  .rpanel { display: none; }
}
@media (max-width: 768px) {
  .body, .body.browser-wide, .body.settings-mode, .body.focus-mode, .body.sched-mode { grid-template-columns: minmax(0, 1fr); }
  .app { height: 100vh; }
  .rail, .sidebar, .settings-nav { display: none; }
  .top-left { width: auto; }
  .kb-row { grid-template-columns: 36px minmax(0, 1fr) 52px; }
  .kb-owner, .kb-sess { display: none; }
  .pg-btn { min-width: 44px; min-height: 44px; }
  .icon-btn, .tab { min-height: 40px; }
}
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
.term-cursor { animation: mio-blink 1.05s steps(1,end) infinite; }
.pop-confirm, .cmd-palette { animation: mio-pop-in 160ms cubic-bezier(0.16,1,0.3,1) both; }
.undo-toast, .update-toast { animation: mio-toast-in 200ms cubic-bezier(0.16,1,0.3,1) both; }
.btn-pri, .btn-sec, .icon-btn, .rail-btn, .tab, .sub-row, .bot-row, .mio-entry, .send-btn, .stop-btn, .pg-btn, .rp-tab, .seg-btn, .cmd-item, .fold-btn, .pill-select, .kb-row { transition: background-color 140ms ease, color 140ms ease, border-color 140ms ease, transform 100ms ease, opacity 140ms ease; }
.btn-pri:active, .btn-sec:active, .icon-btn:active, .send-btn:active, .stop-btn:active, .pg-btn:active { transform: scale(0.96); }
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
      <button class="rail-btn" title="版本更新" aria-label="版本更新">${icon("download", 17)}<span class="rail-dot" aria-hidden="true"></span></button>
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
    <button class="mio-home-tab ${activeTab === "mio" ? "active" : ""}" aria-current="${activeTab === "mio" ? "page" : "false"}" title="Mio（常驻）">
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

function renderComposer({ placeholder = "发消息，@ 或 /", model = "Claude Sonnet 4", effort = "高", pct = 28, streaming = false } = {}) {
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
        ${streaming
          ? `<button class="stop-btn" aria-label="停止生成">${icon("square", 11)}</button>`
          : `<button class="send-btn" aria-label="发送">${icon("arrow-up", 14, "", "2")}</button>`}
      </div>
    </div>
  </div>`;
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
// Screen 01: Mio · 工具调用与无框看板
// ---------------------------------------------------------------------------
const s01 = wrapDoc("Mio · 工具调用与无框看板", () => `<div class="app">
  ${renderTopbarChat("mio")}
  <div class="body">
    ${renderRail("chat")}
    ${renderSidebar("mio")}
    <main class="canvas" aria-label="Mio">
      <div class="chat-scroll">
        <div class="chat-col">
          <div class="msg-user-wrap">
            <div class="msg-user">把侧栏和看板里的边框卡片清掉，顺便让工程 Bot 跑一遍 UI 检查看有没有溢出。</div>
          </div>

          <div class="msg-bot">
            <div class="msg-head">${avatarMio(24)}<strong>Mio</strong><span class="tnum">19:04</span></div>
            <div class="msg-body">
              <button class="step-link" aria-expanded="false"><span>工作了 1 分 42 秒</span>${icon("chevron-right", 13)}</button>

              <button class="tool-row" aria-expanded="false">
                ${icon("file-code", 14)}
                <span class="tool-cmd trunc">read_file · ui/tone/sidebar.css</span>
                <span class="tool-meta tnum">42 行 ${icon("chevron-right", 13)}</span>
              </button>

              <div class="tool-block">
                <div class="tool-block-head">
                  ${icon("terminal", 14)}
                  <span class="tool-block-cmd">node scripts/check-tone-ui.mjs --only sidebar,panels</span>
                  <span class="tool-meta tnum">1.8s ${icon("check", 13)}</span>
                </div>
                <div class="fold-mask" style="max-height:126px">
                  <div class="tool-out">PASS  sidebar  (6 assertions, 412ms)
PASS  panels   (9 assertions, 688ms)
PASS  overflow (1440×900 &amp; 390×844)
INFO  removed nested border wrappers: 11 → 0
INFO  tone audit MUST issues: 0
INFO  layout shift check: 0.00 CLS</div>
                </div>
                <button class="fold-btn" aria-expanded="false">${icon("chevron-down", 13)}<span>展开全部输出（剩余 24 行）</span></button>
              </div>

              <div class="compact-rule tnum">上下文已压缩 · 184k → 48k</div>

              <button class="coord-line">${icon("git-branch", 13)}<span>统筹 · RoamBlocks 工程 Bot · 3 条更新</span>${icon("chevron-right", 13)}</button>

              <p class="prose">已让工程 Bot 去掉嵌套边框并改用底色差与 <code>1px</code> 细线，检查全部通过。右侧可看 #12 看板，点顶栏工作标签可切进去细看。</p>

              <div class="msg-actions">
                <button class="icon-btn" style="width:26px;height:26px" aria-label="复制">${icon("copy", 14)}</button>
                <button class="icon-btn" style="width:26px;height:26px" aria-label="重试">${icon("rotate-ccw", 14)}</button>
              </div>
            </div>
          </div>
        </div>
      </div>

      <div class="composer-dock">
        <button class="floating-pill"><span class="spin-ring" aria-hidden="true"></span><span class="tnum live-shimmer">2 个运行中</span>${icon("chevron-up", 13)}</button>
        ${renderComposer({ model: "Claude Sonnet 4", effort: "高", pct: 28 })}
      </div>
    </main>

    <aside class="rpanel" aria-label="RoamBlocks 工程 Bot 看板">
      ${renderRightTabs("board")}
      <div class="rp-body">
        <button class="back-crumb">${icon("arrow-left", 13)}<span>看板</span></button>
        <div>
          <h2 class="task-title"><span class="task-id tnum">#12</span>侧栏与看板去杂乱</h2>
          <div class="task-status-row"><span class="spin-ring" aria-hidden="true"></span><span class="live-shimmer">进行中</span><span style="color:var(--ink-3)" class="tnum">18:40</span></div>
        </div>

        <button class="session-link-row">
          ${icon("git-branch", 14)}
          <span class="trunc">统筹 · 侧栏重构</span>
          <span style="margin-left:auto;color:var(--ink-3)">${icon("arrow-up-right", 14)}</span>
        </button>

        <div class="kv-table">
          <div class="kv-row">
            <span class="kv-k">负责人</span>
            <span class="kv-v kv-owner">${avatarEng(18)}<span>RoamBlocks 工程 Bot</span></span>
          </div>
          <div class="kv-row">
            <span class="kv-k">关联</span>
            <span class="kv-v kv-owner">${avatarMio(16)}<span>Mio</span></span>
          </div>
          <div class="kv-row">
            <span class="kv-k">完成标准</span>
            <div class="kv-v">
              <div class="fold-mask" style="max-height:92px">
                左侧与右侧统一为无框文档流，禁止嵌套卡片与彩色药丸。会话历史使用固定底边分页条，长输出与说明用渐隐折叠，不裁切任何费用或警告。1440 与 390 视口下无横向溢出。
              </div>
              <button class="fold-btn-plain" aria-expanded="false">${icon("chevron-down", 12)}<span>展开全部说明</span></button>
            </div>
          </div>
        </div>

        <div class="timeline">
          <div class="timeline-head">活动</div>
          <div class="tl-item">
            ${avatarMio(22)}
            <div class="tl-main">
              <div class="tl-meta"><strong>Mio</strong><span class="tnum">18:40</span></div>
              <div class="tl-text">创建任务并同步给工程 Bot</div>
            </div>
          </div>
          <div class="tl-item">
            ${avatarEng(22)}
            <div class="tl-main">
              <div class="tl-meta"><strong>RoamBlocks 工程 Bot</strong><span class="tnum">19:04</span></div>
              <div class="tl-text">移除 11 处嵌套边框，UI 检查通过</div>
            </div>
          </div>
          <button class="fold-btn-plain" style="margin-top:2px">${icon("chevron-down", 12)}<span>再显示 6 条</span></button>
        </div>
      </div>

      <div class="rp-foot">
        <div class="note-input">${icon("plus", 14)}<span>添加备注…</span></div>
      </div>
    </aside>
  </div>
</div>`);

// ---------------------------------------------------------------------------
// Screen 02: 统筹工具流 · 分页会话历史
// ---------------------------------------------------------------------------
const histItems = [
  ["统筹 · 侧栏重构", "去除嵌套边框，接入分页历史条", "刚刚", true],
  ["独立审查 · #14 导航焦点", "键盘可达性与对比度复核", "8m", false],
  ["日常协作", "确认内置浏览器与终端位置", "18:40", false],
  ["统筹 · 输入框工具栏", "统一模型、思考档位与上下文环", "昨天", false],
  ["独立审查 · 深色对比度", "正文字号 >=12px 与弱文校准", "昨天", false],
  ["统筹 · 定时计划迁移", "接入 Cron 摘要与失败重试", "2 天前", false],
  ["记忆检索", "清理旧偏好并合并重复词条", "3 天前", false],
  ["统筹 · 桥接协议", "WebSocket 断线重连与去重", "5 天前", false],
];

const s02 = wrapDoc("统筹工具流 · 分页会话历史", () => `<div class="app">
  ${renderTopbarChat("coord")}
  <div class="body">
    ${renderRail("chat")}
    ${renderSidebar("coord")}
    <main class="canvas" aria-label="统筹会话">
      <div class="ctx-strip">
        <div class="ctx-strip-left">
          ${icon("git-branch", 13)}
          <span style="color:var(--ink);font-weight:500">统筹</span>
          <span style="color:var(--ink-3)">·</span>
          <span>RoamBlocks 工程 Bot</span>
          <span class="bar-eq" aria-hidden="true" style="margin-left:4px"><i></i><i></i><i></i></span>
          <span class="live-shimmer">执行中</span>
        </div>
        <button class="ctx-link tnum"><span>#12 侧栏重构</span>${icon("arrow-up-right", 13)}</button>
      </div>

      <div class="chat-scroll">
        <div class="chat-col">
          <div class="msg-bot">
            <div class="msg-head">${avatarEng(24)}<strong>RoamBlocks 工程 Bot</strong><span class="tnum">19:06</span></div>
            <div class="msg-body">
              <button class="tool-row" aria-expanded="false">
                ${icon("search", 14)}
                <span class="tool-cmd trunc">search_files · border: 1px solid · 14 处</span>
                <span class="tool-meta tnum">0.2s ${icon("chevron-right", 13)}</span>
              </button>

              <div class="tool-block">
                <div class="tool-block-head">
                  ${icon("code", 14)}
                  <span class="tool-block-cmd">edit_file · ui/tone/styles/surface.css</span>
                  <span class="tool-meta tnum"><span style="color:#9EDBB9">+18</span> <span style="color:#E5A0A0">-44</span></span>
                </div>
                <div style="padding:8px 0">
                  <span class="diff-line diff-ctx"> .panel-card {</span>
                  <span class="diff-line diff-del">-  background: #141417;</span>
                  <span class="diff-line diff-del">-  border: 1px solid rgba(255,255,255,0.12);</span>
                  <span class="diff-line diff-del">-  box-shadow: 0 4px 16px rgba(0,0,0,0.35);</span>
                  <span class="diff-line diff-add">+  background: var(--bg-panel);</span>
                  <span class="diff-line diff-add">+  border-bottom: 1px solid var(--line);</span>
                  <span class="diff-line diff-ctx"> }</span>
                </div>
              </div>

              <div class="tool-block">
                <div class="tool-block-head">
                  ${icon("terminal", 14)}
                  <span class="tool-block-cmd">node scripts/guard.mjs staged</span>
                  <span class="tool-meta tnum">0.9s ${icon("check", 13)}</span>
                </div>
                <div class="tool-out" style="padding-bottom:10px">guard: staged clean (0 secrets, 0 oversized files)</div>
              </div>

              <p class="prose">表面样式已收敛，正在等独立审查复核键盘焦点和窄屏折叠。</p>
            </div>
          </div>
        </div>
      </div>

      <div class="composer-dock">
        <div class="undo-toast" role="status" aria-live="polite">
          <span style="display:inline-flex;align-items:center;gap:8px">${icon("archive", 14)}<span>已归档 3 条旧会话</span></span>
          <button class="undo-btn">${icon("undo-2", 12)}<span>撤回</span></button>
        </div>
        ${renderComposer({ placeholder: "继续补充统筹要求…", model: "Claude Opus 4", effort: "高", pct: 46, streaming: true })}
      </div>
    </main>

    <aside class="rpanel" aria-label="会话历史">
      ${renderRightTabs("history")}
      <div class="hist-tools">
        <div class="hist-head-row">
          <div class="seg" role="tablist" aria-label="范围">
            <button class="seg-btn active" role="tab" aria-selected="true">当前 Bot</button>
            <button class="seg-btn" role="tab" aria-selected="false">全部</button>
          </div>
          <span style="font-size:12px;color:var(--ink-3)" class="tnum">128 条</span>
        </div>
        <div class="hist-search">${icon("search", 14)}<span>搜索会话…</span></div>
      </div>

      <div class="hist-list" tabindex="0" aria-label="会话历史列表">
        ${histItems.map(([t, d, time, active]) => `<div class="hist-row ${active ? "active" : ""}">
          <div class="hist-title-line"><span class="hist-title trunc">${t}</span><span class="hist-time tnum">${time}</span></div>
          <div class="hist-desc trunc">${d}</div>
        </div>`).join("")}
      </div>

      <nav class="pager" aria-label="会话历史分页">
        <span class="pager-info tnum">1–25 / 128</span>
        <div class="pager-slots">
          <button class="pg-btn" disabled aria-label="上一页">${icon("chevron-left", 13)}</button>
          <button class="pg-btn current" aria-current="page">1</button>
          <button class="pg-btn">2</button>
          <button class="pg-btn">3</button>
          <button class="pg-btn">4</button>
          <button class="pg-btn">5</button>
          <span class="pg-ellipsis">…</span>
          <button class="pg-btn">6</button>
          <button class="pg-btn" aria-label="下一页">${icon("chevron-right", 13)}</button>
        </div>
      </nav>
    </aside>
  </div>
</div>`);

// ---------------------------------------------------------------------------
// Screen 05: RoamBlocks 工程 Bot · 内置浏览器与终端入口
// ---------------------------------------------------------------------------
const s05 = wrapDoc("RoamBlocks 工程 Bot · 内置浏览器与终端入口", () => `<div class="app">
  ${renderTopbarChat("proj")}
  <div class="body browser-wide">
    ${renderRail("chat")}
    ${renderSidebar("proj")}
    <main class="canvas" aria-label="RoamBlocks 工程 Bot">
      <div class="chat-scroll">
        <div class="chat-col">
          <div class="msg-user-wrap">
            <div class="msg-user">在右侧内置浏览器打开本地预览，顺便看看服务状态需不需要输密码。</div>
          </div>

          <div class="msg-bot">
            <div class="msg-head">${avatarEng(24)}<strong>RoamBlocks 工程 Bot</strong><span class="tnum">19:22</span></div>
            <div class="msg-body">
              <button class="tool-row" aria-expanded="false">
                ${icon("globe", 14)}
                <span class="tool-cmd trunc">open_browser · 127.0.0.1:5173/workbench</span>
                <span class="tool-meta tnum">200 OK ${icon("chevron-right", 13)}</span>
              </button>
              <p class="prose">页面已打开在右侧「浏览器」，点顶部工具栏可切手机视口、截屏回传，或全宽展开成顶栏标签。</p>
              <p class="prose">服务器检查需要输入 <code>sudo</code> 密码，已准备好独立的「终端」标签，按键直连 PTY，不会写入聊天上下文。</p>
              <div style="display:flex;gap:8px;margin-top:2px">
                <button class="floating-pill" style="border-radius:7px;height:30px;padding:0 11px;color:var(--ink)">${icon("terminal", 13)}<span>切到安全终端</span></button>
                <button class="floating-pill" style="border-radius:7px;height:30px;padding:0 11px">${icon("expand", 13)}<span>全宽打开浏览器</span></button>
              </div>
            </div>
          </div>

          <div class="msg-user-wrap">
            <div class="msg-user">好，我先看下响应式排版，没问题再去终端输密码。</div>
          </div>

          <div class="msg-bot">
            <div class="msg-head">${avatarEng(24)}<strong>RoamBlocks 工程 Bot</strong><span class="tnum">19:24</span></div>
            <div class="msg-body">
              <p class="prose">行，截屏丢进来我直接帮你核对边距和折叠点。</p>
            </div>
          </div>
        </div>
      </div>

      <div class="composer-dock">
        ${renderComposer({ model: "Claude Sonnet 4", effort: "中", pct: 31 })}
      </div>
    </main>

    <aside class="rpanel" aria-label="内置浏览器">
      ${renderRightTabs("browser")}
      <div class="br-bar">
        <button class="icon-btn" style="width:26px;height:26px" aria-label="后退">${icon("arrow-left", 14)}</button>
        <button class="icon-btn" style="width:26px;height:26px" aria-label="前进" disabled>${icon("arrow-right", 14)}</button>
        <button class="icon-btn" style="width:26px;height:26px" aria-label="刷新">${icon("rotate-ccw", 13)}</button>
        <div class="url-pill">${icon("globe", 12)}<span class="trunc">127.0.0.1:5173/workbench</span></div>
        <button class="icon-btn active" style="width:26px;height:26px" title="桌面视口" aria-label="桌面视口">${icon("monitor", 14)}</button>
        <button class="icon-btn" style="width:26px;height:26px" title="手机视口" aria-label="手机视口">${icon("smartphone", 14)}</button>
        <button class="icon-btn" style="width:26px;height:26px" title="截屏发给对话" aria-label="截屏发给对话">${icon("camera", 14)}</button>
        <button class="icon-btn" style="width:26px;height:26px" title="全宽打开" aria-label="全宽打开">${icon("expand", 14)}</button>
      </div>

      <div class="br-viewport">
        <div class="br-page">
          <div class="br-page-nav">
            <span style="display:inline-flex;align-items:center;gap:6px;color:var(--ink);font-weight:500">${avatarMio(16)}<span>Mio Preview</span></span>
            <span style="color:var(--ink-3)" class="tnum">v0.3.16</span>
          </div>
          <div class="br-page-body">
            <div>
              <div style="font-size:15px;font-weight:600;color:var(--ink)">侧栏与分页检查</div>
              <div style="font-size:12px;color:var(--ink-3);margin-top:3px">本地热更新预览 · 仅监听 127.0.0.1</div>
            </div>
            <div>
              <div class="br-row"><span style="color:var(--ink)">侧栏嵌套边框</span><span style="color:var(--ink-2)" class="tnum">0</span></div>
              <div class="br-row"><span style="color:var(--ink)">分页条固定底边</span><span style="color:var(--ink-2)" class="tnum">42 px</span></div>
              <div class="br-row"><span style="color:var(--ink)">长区块渐隐遮罩</span><span style="color:var(--ink-2)" class="tnum">72 px</span></div>
              <div class="br-row"><span style="color:var(--ink)">最小字号核对</span><span style="color:var(--ink-2)" class="tnum">12 px</span></div>
              <div class="br-row" style="border-bottom:none"><span style="color:var(--ink)">CLS 布局偏移</span><span style="color:var(--dot-ok)" class="tnum">0.00</span></div>
            </div>
            <div style="margin-top:auto;display:flex;align-items:center;justify-content:space-between;padding-top:12px;border-top:1px solid var(--line);font-size:12px;color:var(--ink-3)">
              <span>状态正常</span>
              <span style="display:inline-flex;align-items:center;gap:4px;color:var(--ink-2)">外部打开 ${icon("external-link", 12)}</span>
            </div>
          </div>
        </div>
      </div>

      <div class="br-status-bar">
        <span class="tnum">本地预览 · 1440×900</span>
        <button class="kbd-chip">${icon("terminal", 12)}<span>切至安全终端 ⌘\\</span></button>
      </div>
    </aside>
  </div>
</div>`);

// ---------------------------------------------------------------------------
// Screen 07: 设置中心 · 角色与推理（重构层级，无聊天顶栏，无嵌套卡片）
// ---------------------------------------------------------------------------
const s07 = wrapDoc("设置中心 · 角色与推理", () => `<div class="app">
  <header class="topbar">
    <div style="display:flex;align-items:center;gap:8px;padding-left:10px">
      <button class="icon-btn" style="width:auto;padding:0 8px;gap:6px;font-size:12px" aria-label="返回工作台">${icon("arrow-left", 14)}<span>返回工作台</span></button>
      <span style="color:var(--line-strong)">/</span>
      <span style="font-size:13px;font-weight:500;color:var(--ink)">设置</span>
    </div>
    <div class="top-right">
      <span class="win-dot">—</span><span class="win-dot">□</span><span class="win-dot">×</span>
    </div>
  </header>

  <div class="body settings-mode">
    ${renderRail("settings")}

    <nav class="settings-nav" aria-label="设置分类">
      <div class="sn-group">
        <div class="sn-label">通用</div>
        <button class="sn-item">${icon("sliders", 15)}<span>外观与快捷键</span></button>
        <button class="sn-item">${icon("terminal", 15)}<span>服务器与登录</span></button>
        <button class="sn-item">${icon("download", 15)}<span>版本与更新</span></button>
      </div>
      <div class="sn-group">
        <div class="sn-label">模型与额度</div>
        <button class="sn-item">${icon("cpu", 15)}<span>模型供应商</span></button>
        <button class="sn-item active" aria-current="page">${icon("sliders", 15)}<span>角色与推理</span></button>
        <button class="sn-item">${icon("activity", 15)}<span>用量与预算</span></button>
      </div>
      <div class="sn-group">
        <div class="sn-label">工作区</div>
        <button class="sn-item">${icon("shield", 15)}<span>Bot 与权限</span></button>
        <button class="sn-item">${icon("git-branch", 15)}<span>渠道与监听</span></button>
      </div>
    </nav>

    <main class="settings-main" aria-label="角色与推理设置">
      <div class="settings-inner">
        <div class="st-head">
          <div>
            <h1 class="st-title">角色与推理</h1>
            <p class="st-sub">按会话角色分配默认模型与推理档位。</p>
          </div>
          <div class="seg" role="tablist" aria-label="作用域">
            <button class="seg-btn active" role="tab" aria-selected="true">全局默认</button>
            <button class="seg-btn" role="tab" aria-selected="false">RoamBlocks</button>
          </div>
        </div>

        <div class="st-rows">
          <div class="st-row">
            <div class="st-row-left">
              <div class="st-row-title">日常主聊</div>
              <div class="st-row-desc">直接对话与常规协作</div>
            </div>
            <div class="st-controls">
              <button class="st-select"><span>Claude Sonnet 4</span>${icon("chevron-down", 13)}</button>
              <button class="st-select sm"><span>中</span>${icon("chevron-down", 13)}</button>
            </div>
          </div>

          <div class="st-row">
            <div class="st-row-left">
              <div class="st-row-title">项目监听</div>
              <div class="st-row-desc">后台事件筛选与简短摘要</div>
            </div>
            <div class="st-controls">
              <button class="st-select"><span>Claude Haiku 4</span>${icon("chevron-down", 13)}</button>
              <button class="st-select sm"><span>关闭</span>${icon("chevron-down", 13)}</button>
            </div>
          </div>

          <div class="st-row">
            <div class="st-row-left">
              <div class="st-row-title">项目统筹</div>
              <div class="st-row-desc">任务拆分、源码改动与推进</div>
            </div>
            <div class="st-controls">
              <button class="st-select"><span>Claude Opus 4</span>${icon("chevron-down", 13)}</button>
              <button class="st-select sm"><span>高</span>${icon("chevron-down", 13)}</button>
            </div>
          </div>

          <div class="st-row">
            <div class="st-row-left">
              <div class="st-row-title">独立审查</div>
              <div class="st-row-desc">与执行模型隔离的质量复核</div>
            </div>
            <div class="st-controls">
              <button class="st-select"><span>GPT-5</span>${icon("chevron-down", 13)}</button>
              <button class="st-select sm"><span>高</span>${icon("chevron-down", 13)}</button>
            </div>
          </div>

          <div class="st-row">
            <div class="st-row-left">
              <div class="st-row-title">预算内自动降级</div>
              <div class="st-row-desc">接近上限时优先切换轻量模型</div>
            </div>
            <div class="st-controls">
              <button class="switch" role="switch" aria-checked="true" aria-label="预算内自动降级"></button>
            </div>
          </div>
        </div>

        <div class="st-foot">
          <button class="danger-ghost" aria-expanded="true">${icon("rotate-ccw", 14)}<span>恢复默认配置</span></button>
          <span style="font-size:12px;color:var(--ink-3)">用量与预算请前往左侧独立页管理</span>

          <div class="pop-confirm" role="alertdialog" aria-label="确认恢复默认配置">
            <div class="pop-title">重置 4 项角色配置？</div>
            <div class="pop-desc">仅影响当前「全局默认」作用域。</div>
            <div class="pop-actions">
              <button class="btn-sec">取消</button>
              <button class="btn-pri">确认重置</button>
            </div>
          </div>
        </div>
      </div>
    </main>
  </div>
</div>`);

// ---------------------------------------------------------------------------
// Screen 03: 专注对话 · 独立审查与热更新确认
// ---------------------------------------------------------------------------
const s03 = wrapDoc("专注对话 · 独立审查与热更新确认", () => `<div class="app">
  ${renderTopbarChat("review", false)}
  <div class="body focus-mode">
    ${renderRail("chat")}
    ${renderSidebar("review")}
    <main class="canvas" aria-label="独立审查会话">
      <div class="ctx-strip">
        <div class="ctx-strip-left">
          ${icon("shield", 13)}
          <span style="color:var(--ink);font-weight:500">独立审查</span>
          <span style="color:var(--ink-3)">·</span>
          <span>RoamBlocks 工程 Bot</span>
        </div>
        <button class="ctx-link tnum"><span>#14 导航焦点与热更新</span>${icon("arrow-up-right", 13)}</button>
      </div>

      <div class="chat-scroll">
        <div class="chat-col">
          <div class="msg-bot">
            <div class="msg-head">${avatarEng(24)}<strong>RoamBlocks 工程 Bot</strong><span class="tnum">19:31</span></div>
            <div class="msg-body">
              <button class="tool-row" aria-expanded="false">
                ${icon("file-code", 14)}
                <span class="tool-cmd trunc">read_file · ui/tone/focus-ring.css</span>
                <span class="tool-meta tnum">28 行 ${icon("chevron-right", 13)}</span>
              </button>

              <div class="tool-block">
                <div class="tool-block-head">
                  ${icon("terminal", 14)}
                  <span class="tool-block-cmd">node scripts/guard.mjs all</span>
                  <span class="tool-meta tnum">1.4s ${icon("check", 13)}</span>
                </div>
                <div class="tool-out" style="padding-bottom:10px">guard: all checks clean (0 secrets, 0 warnings, 14 files)</div>
              </div>

              <p class="prose">键盘焦点与 <code>1440×900</code> / <code>390×844</code> 折叠复核已通过，可以热更新到当前窗口。该操作会改动正式环境，请确认后执行。</p>

              <div class="approval-well" role="region" aria-label="等待确认热更新">
                <div class="ap-head">
                  <div class="ap-title">${icon("shield", 16)}<span>热更新到正式环境</span></div>
                  <span class="ap-tag"><span class="beacon-warn" aria-hidden="true"></span><span>待确认</span></span>
                </div>
                <div class="ap-kv">
                  <div class="ap-line"><span class="ap-k">目标命令</span><span class="ap-v"><code>pi-roam --dir .local/pi-roam apply</code></span></div>
                  <div class="ap-line"><span class="ap-k">回退快照</span><span class="ap-v tnum">保留上一版 v0.3.15（失败可一键恢复）</span></div>
                  <div class="ap-line"><span class="ap-k">影响范围</span><span class="ap-v">当前工作台窗口 UI 插件，不重启会话进程</span></div>
                </div>
                <div class="ap-foot">
                  <span class="ap-hint">批准前不会写入正式环境</span>
                  <div class="ap-actions">
                    <button class="btn-sec">拒绝</button>
                    <button class="btn-pri">批准并热更新</button>
                  </div>
                </div>
              </div>

              <div class="msg-actions">
                <button class="icon-btn" style="width:26px;height:26px" aria-label="复制">${icon("copy", 14)}</button>
                <button class="icon-btn" style="width:26px;height:26px" aria-label="重试">${icon("rotate-ccw", 14)}</button>
              </div>
            </div>
          </div>
        </div>
      </div>

      <div class="composer-dock">
        ${renderComposer({ placeholder: "补充审查意见…", model: "GPT-5", effort: "高", pct: 19 })}
      </div>
    </main>
  </div>
</div>`);

// ---------------------------------------------------------------------------
// Screen 04: 全局看板 · 跨 Bot 任务与进度
// ---------------------------------------------------------------------------
const boardGroups = [
  {
    label: "进行中",
    dot: "live",
    rows: [
      ["#12", "侧栏与看板去杂乱", "eng", "RoamBlocks 工程 Bot", "统筹 · 侧栏重构", "git-branch", "18:40"],
      ["#15", "同步 v10 规范至全量界面", "mio", "Mio", "Mio", "message-square", "19:18"],
      ["#16", "独立安全终端 PTY 接入方案", "eng", "RoamBlocks 工程 Bot", "统筹 · 桥接协议", "git-branch", "19:26"],
    ],
  },
  {
    label: "待审查",
    dot: "warn",
    rows: [
      ["#14", "导航焦点与热更新", "eng", "RoamBlocks 工程 Bot", "独立审查 · #14", "shield", "19:31"],
      ["#13", "内置浏览器手机视口切换", "eng", "RoamBlocks 工程 Bot", "独立审查 · #14", "shield", "17:52"],
    ],
  },
  {
    label: "已完成",
    dot: "ok",
    rows: [
      ["#11", "物理隔离 Mio 与工作会话", "mio", "Mio", "Mio", "message-square", "今天"],
      ["#10", "会话历史接入固定底边分页条", "eng", "RoamBlocks 工程 Bot", "统筹 · 侧栏重构", "git-branch", "今天"],
      ["#9", "重构设置中心三组无框层级", "eng", "RoamBlocks 工程 Bot", "统筹 · 输入框工具栏", "git-branch", "昨天"],
      ["#8", "Kubai Line 图标全量替换", "eng", "RoamBlocks 工程 Bot", "统筹 · 输入框工具栏", "git-branch", "昨天"],
      ["#7", "长区块 72px 渐隐折叠规范", "mio", "Mio", "Mio", "message-square", "2 天前"],
    ],
  },
];

const s04 = wrapDoc("全局看板 · 跨 Bot 任务与进度", () => `<div class="app">
  ${renderTopbarChat("none", false)}
  <div class="body focus-mode">
    ${renderRail("board")}
    ${renderSidebar("none")}
    <main class="page-main" aria-label="全局看板">
      <div class="page-head">
        <div class="page-title-wrap">
          <h1 class="page-title">看板</h1>
          <span class="page-count tnum">21 项</span>
        </div>
        <div class="page-actions">
          <div class="seg" role="tablist" aria-label="状态筛选">
            <button class="seg-btn active" role="tab" aria-selected="true">全部</button>
            <button class="seg-btn" role="tab" aria-selected="false">进行中</button>
            <button class="seg-btn" role="tab" aria-selected="false">待审查</button>
            <button class="seg-btn" role="tab" aria-selected="false">已完成</button>
          </div>
          <button class="btn-pri" style="display:inline-flex;align-items:center;gap:5px;height:30px;padding:0 12px">${icon("plus", 13)}<span>新建任务</span></button>
        </div>
      </div>

      <div class="kb-scroll" tabindex="0" aria-label="任务列表">
        <div class="kb-wrap">
          ${boardGroups.map((g) => `<section aria-label="${g.label}">
            <div class="kb-head">
              <span class="kb-head-l">${g.dot === "live" ? `<span class="spin-ring" aria-hidden="true"></span><span class="live-shimmer">${g.label}</span>` : g.dot === "warn" ? `<span class="beacon-warn" aria-hidden="true"></span><span>${g.label}</span>` : `<span class="sdot ${g.dot}"></span><span>${g.label}</span>`}</span>
              <span class="tnum">${g.rows.length}</span>
            </div>
            ${g.rows.map(([id, title, av, owner, sess, sic, time]) => `<div class="kb-row">
              <span class="kb-id tnum">${id}</span>
              <span class="kb-title"><span class="trunc">${title}</span></span>
              <span class="kb-owner">${av === "mio" ? avatarMio(18) : avatarEng(18)}<span class="trunc">${owner}</span></span>
              <button class="kb-sess">${icon(sic, 12)}<span class="trunc">${sess}</span></button>
              <span class="kb-time tnum">${time}</span>
            </div>`).join("")}
          </section>`).join("")}
        </div>
      </div>

      <nav class="pager" aria-label="看板分页" style="padding:0 28px">
        <span class="pager-info tnum">1–10 / 21</span>
        <div class="pager-slots">
          <button class="pg-btn" disabled aria-label="上一页">${icon("chevron-left", 13)}</button>
          <button class="pg-btn current" aria-current="page">1</button>
          <button class="pg-btn">2</button>
          <button class="pg-btn">3</button>
          <button class="pg-btn" aria-label="下一页">${icon("chevron-right", 13)}</button>
        </div>
      </nav>
    </main>
  </div>
</div>`);

// ---------------------------------------------------------------------------
// Screen 06: 定时与记忆 · 计划任务与长期记忆
// ---------------------------------------------------------------------------
const schedules = [
  ["每日构建与依赖检查", "0 9 * * 1-5", "eng", "今天 09:00 · 通过", true],
  ["会话归档与记忆整理", "0 23 * * *", "mio", "昨天 23:00 · 归档 4 条", true],
  ["周报摘要与待验收汇总", "0 18 * * 5", "mio", "上周五 · 已暂停", false],
];
const recentRuns = [
  ["ok", "每日构建与依赖检查", "通过 · 42s", "今天 09:00"],
  ["ok", "会话归档与记忆整理", "归档 4 条", "昨天 23:00"],
  ["ok", "每日构建与依赖检查", "通过 · 39s", "昨天 09:00"],
  ["warn", "会话归档与记忆整理", "跳过 1 条锁文件", "2 天前"],
];
const memories = [
  ["默认深色无框极简风格", "严格遵循 90/9/1，用底色差与 1px 细线替代嵌套边框卡片。", "偏好 · 2 天前"],
  ["本地服务仅监听 127.0.0.1", "禁止远程访问、自动部署或向外部发送会话内容。", "约束 · 5 天前"],
  ["不展示虚构占位 Bot", "工作台仅保留 Mio 与 RoamBlocks 工程 Bot，不加文档站或知识库。", "产品 · 1 周前"],
  ["高代价批量重置用 Pop Confirm", "低代价可逆操作直接生效并提供 Undo Toast。", "交互 · 今天"],
];

const s06 = wrapDoc("定时与记忆 · 计划任务与长期记忆", () => `<div class="app">
  ${renderTopbarChat("none", true)}
  <div class="body sched-mode">
    ${renderRail("schedule")}

    <nav class="settings-nav" aria-label="定时与记忆分类">
      <div class="sn-group">
        <div class="sn-label">定时</div>
        <button class="sn-item active" aria-current="page">${icon("clock", 15)}<span>运行中计划</span></button>
        <button class="sn-item">${icon("activity", 15)}<span>执行日志</span></button>
      </div>
      <div class="sn-group">
        <div class="sn-label">记忆</div>
        <button class="sn-item">${icon("brain", 15)}<span>长期记忆</span></button>
        <button class="sn-item">${icon("sliders", 15)}<span>工作偏好</span></button>
      </div>
    </nav>

    <main class="page-main" aria-label="定时计划">
      <div class="page-head">
        <div class="page-title-wrap">
          <h1 class="page-title">定时计划</h1>
          <span class="page-count tnum">3 项</span>
        </div>
        <button class="btn-pri" style="display:inline-flex;align-items:center;gap:5px;height:30px;padding:0 12px">${icon("plus", 13)}<span>新建计划</span></button>
      </div>

      <div class="kb-scroll" tabindex="0" aria-label="计划与执行记录">
        <div style="max-width:720px;margin:0 auto">
          ${schedules.map(([name, cron, av, last, on]) => `<div class="sch-row">
            <div class="sch-left">
              <div class="sch-title"><span>${name}</span></div>
              <div class="sch-meta">
                ${av === "mio" ? avatarMio(16) : avatarEng(16)}
                <span class="sch-cron tnum">${cron}</span>
                <span>·</span>
                <span class="tnum">${last}</span>
              </div>
            </div>
            <div class="sch-right">
              <button class="switch ${on ? "" : "off"}" role="switch" aria-checked="${on}" aria-label="${name}"></button>
            </div>
          </div>`).join("")}

          <div style="padding-top:26px">
            <div class="timeline-head" style="padding:0 4px 8px;border-bottom:1px solid var(--line)">最近执行</div>
            ${recentRuns.map(([st, name, note, time]) => `<div class="run-row">
              <span class="sdot ${st}"></span>
              <span class="run-name trunc">${name}</span>
              <span class="run-note trunc tnum">${note}</span>
              <span class="run-time tnum">${time}</span>
            </div>`).join("")}
            <button class="fold-btn-plain" style="margin:10px 4px 0">${icon("chevron-down", 12)}<span>再显示 12 条</span></button>
          </div>
        </div>
      </div>

      <div class="composer-dock" style="padding:10px 28px 16px">
        <div class="undo-toast" role="status" aria-live="polite" style="max-width:720px">
          <span style="display:inline-flex;align-items:center;gap:8px">${icon("clock", 14)}<span>已暂停 1 项计划</span></span>
          <button class="undo-btn">${icon("undo-2", 12)}<span>撤回</span></button>
        </div>
      </div>
    </main>

    <aside class="rpanel" aria-label="长期记忆">
      <div class="rp-head" style="padding:0 16px">
        <span style="display:inline-flex;align-items:center;gap:7px;font-size:13px;font-weight:600;color:var(--ink)">${icon("brain", 14)}<span>长期记忆</span></span>
        <span style="font-size:12px;color:var(--ink-3)" class="tnum">18 条</span>
      </div>
      <div style="padding:10px 16px;border-bottom:1px solid var(--line);flex-shrink:0">
        <div class="hist-search">${icon("search", 14)}<span>搜索记忆…</span></div>
      </div>
      <div class="mem-list" tabindex="0" aria-label="记忆列表">
        ${memories.map(([t, d, meta]) => `<div class="mem-item">
          <div class="mem-t">${t}</div>
          <div class="mem-d">${d}</div>
          <div class="mem-foot tnum"><span>${meta}</span></div>
        </div>`).join("")}
        <button class="fold-btn-plain" style="margin-top:10px">${icon("chevron-down", 12)}<span>再显示 14 条</span></button>
      </div>
    </aside>
  </div>
</div>`);

// ---------------------------------------------------------------------------
// Screen 08: 命令面板与系统入口 · ⌘K 与更新提示
// ---------------------------------------------------------------------------
const s08 = wrapDoc("命令面板与系统入口 · ⌘K 与更新提示", () => `<div class="app">
  ${renderTopbarChat("mio", true)}
  <div class="body">
    ${renderRail("chat")}
    ${renderSidebar("mio")}
    <main class="canvas" aria-label="Mio">
      <div class="chat-scroll">
        <div class="chat-col">
          <div class="msg-user-wrap"><div class="msg-user">把侧栏和看板里的边框卡片清掉，顺便让工程 Bot 跑一遍 UI 检查看有没有溢出。</div></div>
          <div class="msg-bot">
            <div class="msg-head">${avatarMio(24)}<strong>Mio</strong><span class="tnum">19:04</span></div>
            <div class="msg-body">
              <p class="prose">已让工程 Bot 去掉嵌套边框并改用底色差与 <code>1px</code> 细线，检查全部通过。</p>
            </div>
          </div>
        </div>
      </div>
      <div class="composer-dock">
        ${renderComposer({ model: "Claude Sonnet 4", effort: "高", pct: 28 })}
      </div>
    </main>
    <aside class="rpanel" aria-label="RoamBlocks 工程 Bot 看板">
      ${renderRightTabs("board")}
      <div class="rp-body">
        <div>
          <h2 class="task-title"><span class="task-id tnum">#12</span>侧栏与看板去杂乱</h2>
          <div class="task-status-row"><span class="sdot live"></span><span>进行中</span><span style="color:var(--ink-3)" class="tnum">18:40</span></div>
        </div>
      </div>
    </aside>
  </div>

  <div class="overlay-scrim" role="dialog" aria-modal="true" aria-label="命令面板">
    <div class="cmd-palette">
      <div class="cmd-search">
        ${icon("search", 16)}
        <span>搜索会话、任务或命令…</span>
        <kbd class="cmd-kbd">Esc</kbd>
      </div>
      <div class="cmd-body">
        <div class="cmd-group-label">快速跳转</div>
        <button class="cmd-item active">${avatarMio(18)}<span>Mio</span><span class="cmd-item-meta">常驻</span></button>
        <button class="cmd-item">${avatarEng(18)}<span>RoamBlocks 工程 Bot</span><span class="cmd-item-meta">项目 Bot</span></button>
        <button class="cmd-item">${icon("git-branch", 15)}<span>统筹 · 侧栏重构</span><span class="cmd-item-meta">运行中</span></button>

        <div class="cmd-group-label">常用操作</div>
        <button class="cmd-item">${icon("plus", 15)}<span>新建项目 Bot</span><span class="cmd-item-meta">⌘N</span></button>
        <button class="cmd-item">${icon("terminal", 15)}<span>打开独立安全终端</span><span class="cmd-item-meta">⌘\\</span></button>
        <button class="cmd-item">${icon("globe", 15)}<span>打开内置浏览器</span><span class="cmd-item-meta">⌘B</span></button>
        <button class="cmd-item">${icon("settings", 15)}<span>进入设置</span><span class="cmd-item-meta">⌘,</span></button>

        <div class="cmd-group-label">最近任务</div>
        <button class="cmd-item">${icon("kanban", 15)}<span>#12 侧栏与看板去杂乱</span><span class="cmd-item-meta">进行中</span></button>
        <button class="cmd-item">${icon("shield", 15)}<span>#14 导航焦点与热更新</span><span class="cmd-item-meta">待审查</span></button>
      </div>
      <div class="cmd-foot">
        <span>↑↓ 选择 · ↵ 打开 · Esc 关闭</span>
        <span class="tnum">9 项结果</span>
      </div>
    </div>
  </div>

  <div class="update-toast" role="status" aria-live="polite">
    ${icon("download", 14)}
    <span><strong>v0.3.17 可用</strong><span class="update-toast-sub"> · 修复终端缩放</span></span>
    <button class="btn-sec" style="height:24px;padding:0 8px">稍后</button>
    <button class="btn-pri" style="height:24px;padding:0 8px">查看更新</button>
  </div>
</div>`);

// ---------------------------------------------------------------------------
// Screen 09: 独立安全终端 · 密码直连 PTY
// ---------------------------------------------------------------------------
const s09 = wrapDoc("独立安全终端 · 密码直连 PTY", () => `<div class="app">
  ${renderTopbarChat("proj", true)}
  <div class="body browser-wide">
    ${renderRail("chat")}
    ${renderSidebar("proj")}
    <main class="canvas" aria-label="RoamBlocks 工程 Bot">
      <div class="chat-scroll">
        <div class="chat-col">
          <div class="msg-user-wrap">
            <div class="msg-user">帮我重启一下服务，应该要输 sudo 密码。</div>
          </div>

          <div class="msg-bot">
            <div class="msg-head">${avatarEng(24)}<strong>RoamBlocks 工程 Bot</strong><span class="tnum">19:26</span></div>
            <div class="msg-body">
              <p class="prose">已打开右侧「终端」。按键直连独立 PTY，密码不会写入聊天上下文或日志。</p>
              <p class="prose">输入完成后若状态显示 <code>active (running)</code>，告诉我一声我继续做联调检查。</p>
            </div>
          </div>
        </div>
      </div>

      <div class="composer-dock">
        ${renderComposer({ model: "Claude Sonnet 4", effort: "中", pct: 33 })}
      </div>
    </main>

    <aside class="rpanel" aria-label="独立安全终端">
      ${renderRightTabs("terminal")}
      <div class="term-bar">
        <div class="term-host"><span class="beacon ok" aria-hidden="true"></span><span class="trunc">prod-srv · zsh</span></div>
        <div class="term-tools">
          <button class="icon-btn" style="width:26px;height:26px" title="新建终端" aria-label="新建终端">${icon("plus", 14)}</button>
          <button class="icon-btn" style="width:26px;height:26px" title="清屏" aria-label="清屏">${icon("rotate-ccw", 13)}</button>
          <button class="icon-btn" style="width:26px;height:26px" title="全宽打开" aria-label="全宽打开">${icon("expand", 14)}</button>
        </div>
      </div>
      <div class="term-notice">
        ${icon("shield", 13)}
        <span>独立 PTY · 密码与按键不写入模型上下文</span>
      </div>
      <div class="term-screen" tabindex="0" aria-label="安全终端输出"><span class="t-dim">demo@local </span><span class="t-acc">~/app</span> $ systemctl status pi-roam
<span class="t-ok">● </span><span class="t-hi">pi-roam.service</span> - Pi Roam Workbench
   Loaded: loaded (pi-roam.service; enabled)
   Active: <span class="t-ok">active (running)</span> since 14:12:08 CST
  Address: 127.0.0.1:4173
   Memory: 186.4M

<span class="t-dim">demo@local </span><span class="t-acc">~/app</span> $ sudo systemctl restart pi-roam
[sudo] password for owner: ••••••••<span class="term-cursor" aria-hidden="true"></span></div>
      <div class="br-status-bar">
        <span class="tnum">SSH · 127.0.0.1 · 24×80</span>
        <button class="kbd-chip">${icon("globe", 12)}<span>切至内置浏览器 ⌘B</span></button>
      </div>
    </aside>
  </div>
</div>`);

const designMd = `# Mio Desktop UI · Design System (v10 去 Slop 极简无框版)

## 1. 核心定位与视觉原则
- 产品名：**Mio**（个人 Agent 工作台，仓库 \`owner/RoamBlocks\`）。仅展示真实 Bot：**Mio** 与 **RoamBlocks 工程 Bot**，禁止虚构占位项目。
- **Tone UI v1.3 × Orca 极简深色（严格 90 / 9 / 1）**：用极低对比度底色差、留白与 \`1px\` 细分割线替代大边框卡片。禁止嵌套卡片（\`TONE-020\`）、满屏彩色药丸、KPI 大进度条与 \`01 ·\` 编号装饰。
- **文案减半**：移除至少 50% 冗余文案，i18n 遵循信达雅。
- **图标与头像体系**：全量使用 **Kubai Icons (\`line\` 风格，MIT 许可，\`stroke-width: 1.5\`, \`viewBox="0 0 24 24"\`)**。产品对外名称统一为 **Mio**；**Mio** 正式头像锁定无边框纯黑白猫耳少女徽记（\`v8\`，白底圆形徽章，\`center/88%\` 留约 \`6%\` 内边距防止耳尖与丝带贴边）；其他工程 Bot 头像使用极简内联 SVG。

## 2. 色板与排版
- \`--bg-chrome\`: \`#0A0A0B\`（顶栏、最左全局窄栏）
- \`--bg-panel\`: \`#0D0D0E\`（左侧 Bots 栏、右侧 Bot 工具栏、设置二级栏）
- \`--bg-canvas\`: \`#111113\`（主画布）
- \`--bg-well\`: \`#0C0C0E\`（代码块、工具输出底）
- \`--bg-elevated\`: \`#18181B\`（输入器、用户消息气泡、轻浮层）
- \`--line\`: \`rgba(255,255,255,0.06)\` · \`--line-strong\`: \`rgba(255,255,255,0.10)\`
- 文字层级：\`#F4F4F5\` / \`#A1A1AA\` / \`#71717A\`；字号 \`>=12px\`，字重 \`400 / 500 / 600\`，数值使用 \`tabular-nums\`。

## 3. 四区桌面骨架
- **顶栏 (\`40px\`)**：聊天态将常驻 **\`Mio\`** 入口与右侧工作会话标签栏（\`RoamBlocks 工程 Bot\` / \`统筹\` / \`独立审查\` / \`+\`）用竖线物理隔开，不写「主聊天」。**设置态收起聊天标签**，仅留 \`← 返回工作台 / 设置\`。
- **最左全局窄栏 (\`48px\`)**：上方 \`对话\`、\`看板\`、\`定时\`、\`记忆\`；底部 \`更新\`（微点提示）、\`设置\`（\`settings\` 图标，删 \`$\`）、站长头像。
- **左侧栏 (\`240px\`)**：\`搜索 ⌘K\` 下方用横线物理隔开两区：上方独立放置常驻 **\`Mio\`**；下方为 **\`项目 Bots\`**（\`RoamBlocks 工程 Bot\`）。**右键项目 Bot** 唤起上下文菜单直达 **\`Bot 设置\`**、\`新建统筹会话\`、\`打开项目目录\`、\`独立安全终端\`；点击 Bot 本身直接进入对话，不单列「主聊天」子项。Bot 下方一级挂 **\`统筹\`**，正在执行的开发与审查会话（\`开发 · 侧栏重构\`、\`独立审查 · #14\`）再缩进一级挂在 **\`统筹\`** 下面。底部 \`+ 新建项目 Bot\`。
- **右侧 Bot 工具栏 (\`420px\` / 浏览器 \`460px\`)**：统一 5 个短标签：**\`看板\` | \`历史\` | \`浏览器\` | \`终端\` | \`文件\`**。
  - **浏览器**：地址栏 + 桌面/手机视口切换 + \`截屏发给对话\` + \`全宽\` 展开至顶栏标签。
  - **终端**：独立安全 PTY（不进模型上下文，支持 \`sudo\` / \`ssh\` / \`gh\` 输密码）。

## 4. 关键交互规范
- **取消与确认**：低代价可批量连续取消的操作直接生效并给 **Undo Toast**（如归档会话）；有代价批量重置使用就地 **Pop Confirm**（如恢复默认配置）。
- **长列表与长区块延续策略**：
  - \`Pages\`（会话历史/日志/账单）：底边固定 \`42px\` 分页条（\`nav\` 地标、\`aria-current="page"\`、桌面 \`26px\` 格、触屏 \`44px\`、固定槽位不跳动）。
  - \`Show more: fold\`（长工具输出/长完成标准）：\`72px\` CSS \`mask-image\` 渐隐折叠，不裁切费用/限额/警告。
  - \`Show more: add\`（活动流）：明确标出剩余条数（如\`再显示 6 条\`）。
  - \`Scroll\`（聊天流）：纯浏览滚动，顶部新消息不强行顶移视野。
- **设置中心信息层级**：独立全屏视图，左侧 3 组（\`通用\` / \`模型与额度\` / \`工作区\`），每页单一职责，采用无框 Settings Rows（\`max-width: 720px\`）。

## 5. 执行态动效与交互微动效
- **设计克制**：仅使用 \`transform\` 与 \`opacity\`（GPU 合成层，禁 \`transition-all\`），微交互 \`<=220ms\`，持续脉冲仅用于真实执行中/待确认/在线连接状态。
- **语义化执行态组件**：
  - \`.spin-ring\`（\`0.9s linear\`）：正在运行的代码开发或活跃任务（顶栏工作标签、侧栏执行会话、\`#12\` 状态、浮层「运行中」胶囊）。
  - \`.beacon\`（\`1.8s\` 涟漪扩散）：项目 Bot 活跃计数微标、候选待确认提示；\`.beacon.ok\` 用于本机节点与 SSH 终端已连接态。
  - \`.beacon-warn\`（\`2.2s\` 呼吸脉冲）：待确认热更新、独立审查、离线重连横幅。
  - \`.live-shimmer\`（\`2.4s\` 扫光文字）：执行中文案（\`执行中\` / \`进行中\` / \`开发中\`），\`prefers-reduced-motion\` 自动退回静态 \`--ink-2\`。
  - \`.bar-eq\`（3 柱均衡波纹）：统筹/流式执行中指示。
  - \`.term-cursor\`（\`1.05s steps(1)\`）：独立 PTY 光标闪烁。
- **浮层与触感**：右键菜单/\`Pop Confirm\`/命令面板使用 \`mio-pop-in\`（\`160ms\`）；\`Undo Toast\`/更新提示使用 \`mio-toast-in\`（\`200ms\`）；主次按钮与图标按钮按压 \`scale(0.96)\`（\`100ms\`）。
- **无障碍兜底**：全局支持 \`@media (prefers-reduced-motion: reduce)\`，关闭所有动画与过渡并恢复 \`.live-shimmer\` 可读文本颜色。
`;

const files = {
  "DESIGN.md": designMd,
  "01-Bunny-Main-Light.html": s01,
  "02-Bot-Direct-Chat.html": s02,
  "03-Bunny-Approval-Blocked.html": s03,
  "04-Bunny-Main-Dark.html": s04,
  "05-Server-Terminal.html": s05,
  "06-Memory-Schedule.html": s06,
  "07-Settings-Budget.html": s07,
  "08-System-Overlays.html": s08,
  "09-Secure-Terminal.html": s09,
};

for (const [name, content] of Object.entries(files)) {
  if (/lmy414|大肥鱼|大肥龙|magpie|三视库|千小妹/i.test(content)) {
    throw new Error(`Privacy check failed in ${name}`);
  }
  if (name.endsWith(".html")) {
    if (content.includes("主聊天")) {
      throw new Error(`Redundant label "主聊天" found in ${name}`);
    }
    const bytes = Buffer.byteLength(content, "utf8");
    if (bytes >= 45056) {
      throw new Error(`File ${name} exceeds 44 KB (${bytes} bytes)`);
    }
  }
  const p = path.join(OUT, name);
  fs.writeFileSync(p, content, "utf8");
  console.log(`Wrote ${name}: ${Buffer.byteLength(content, "utf8")} bytes`);
}
