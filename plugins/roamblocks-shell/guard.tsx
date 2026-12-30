import { Component, type ReactNode } from "react";

/**
 * What the page shows instead of the shell's own drawing when that throws: the built-in bar, or nothing. A failure
 * here must never take the page down with it.
 */
export class Guard extends Component<
	{ readonly fallback: ReactNode; readonly children: ReactNode },
	{ failed: boolean }
> {
	state = { failed: false };

	static getDerivedStateFromError() {
		return { failed: true };
	}

	render() {
		return this.state.failed ? this.props.fallback : this.props.children;
	}
}
