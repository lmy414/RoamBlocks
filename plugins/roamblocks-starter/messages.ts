// The plugin's texts people read: its ticks' labels, its kind's and view's titles, its button.

import { starterPlugin } from "./plugin.ts";

export const messages = starterPlugin.messages({
	en: {
		kindTitle: "Counter",
		view: "Count",
		tickRead: "Read",
		tickWrite: "Count",
		increment: "+1",
	},
	de: {
		kindTitle: "Zähler",
		view: "Stand",
		tickRead: "Lesen",
		tickWrite: "Zählen",
		increment: "+1",
	},
});

// 自举验证注释：Agent 与站长都改这个文件。
