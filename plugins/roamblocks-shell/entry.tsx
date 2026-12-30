import styles from "./entry.module.css";
import { Avatar } from "./portrait.tsx";

export function Entry({ bound, open, manage }: { bound: boolean; open: () => void; manage: () => void }) {
	const title = bound ? "回到总管" : "设置总管";
	return (
		<div data-assistant-entry="" className={styles.entry}>
			<button
				type="button"
				className={styles.home}
				aria-label={title}
				title={bound ? "回到总管（右键管理）" : title}
				onClick={open}
				onContextMenu={(event) => {
					event.preventDefault();
					manage();
				}}
			>
				<Avatar />
			</button>
		</div>
	);
}
