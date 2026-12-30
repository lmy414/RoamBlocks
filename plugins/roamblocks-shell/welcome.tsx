import { Avatar } from "./portrait.tsx";
import styles from "./welcome.module.css";

export function Welcome() {
	return (
		<span className={styles.welcome} data-lead-welcome="">
			<span aria-hidden="true" className={styles.avatar}>
				<Avatar />
			</span>
			<span className={styles.copy}>
				<strong>今天聊点什么？</strong>
				<span>一句闲聊，一个想法，或是一件想交给我的事。</span>
			</span>
		</span>
	);
}
