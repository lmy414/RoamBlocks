// A monochrome night owl, drawn locally at both sizes.
export function Avatar() {
	return (
		<svg aria-hidden="true" viewBox="0 0 80 80" width="100%" height="100%" fill="var(--primitive-color-black)">
			<rect width="80" height="80" rx="19" fill="var(--primitive-color-white)" />
			<path d="M10 14Q20 14 29 20Q40 16 51 20Q60 14 70 14L66 34C73 49 62 66 40 68C18 66 7 49 14 34Z" />
			<path fill="var(--primitive-color-white)" d="M40 36C16 10 5 53 40 63C75 53 64 10 40 36Z" />
			<circle cx="29" cy="41" r="6" />
			<circle cx="51" cy="41" r="6" />
			<path d="M36 47L40 45L44 47L40 53ZM40 5Q41 11 47 12Q41 13 40 19Q39 13 33 12Q39 11 40 5" />
			<g fill="var(--primitive-color-white)">
				<circle cx="31" cy="39" r="2" />
				<circle cx="53" cy="39" r="2" />
			</g>
		</svg>
	);
}
