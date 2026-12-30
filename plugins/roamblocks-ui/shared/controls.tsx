import type { ComponentProps, ReactNode } from "react";
import { classes, recipeClass } from "./class-name.ts";
import styles from "./controls.module.css";
import recipes from "./recipes.module.css";

/** Attach a recipe and its Elanor tokens to one node, including portal roots. */
export function toneClass(name: string, extra?: string): string {
	return recipeClass(styles.scope, recipes, name, extra);
}

export function ToneScope({ className, ...props }: ComponentProps<"div">) {
	return <div {...props} className={classes(styles.scope, className)} />;
}

type ButtonProps = ComponentProps<"button"> & {
	variant?: "primary" | "secondary" | "ghost";
	size?: "sm" | "md";
};

export function ToneButton({ variant = "primary", size = "md", type = "button", className, ...props }: ButtonProps) {
	return (
		<button
			{...props}
			type={type}
			data-variant={variant}
			data-size={size}
			className={toneClass("btn", classes(styles.button, className))}
		/>
	);
}

export function ToneInput({ className, ...props }: ComponentProps<"input">) {
	return <input {...props} className={toneClass("input", classes(styles.input, className))} />;
}

export function ToneAvatar({ children }: { children?: ReactNode }) {
	return (
		<span className={toneClass("avatar")}>
			<span className={styles.initials}>{children}</span>
		</span>
	);
}

export function ToneBadge({ className, ...props }: ComponentProps<"span">) {
	return <span {...props} className={toneClass("badge", classes(styles.badge, className))} />;
}
