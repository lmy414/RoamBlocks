// Original local drawings. A missing or broken profile image never makes a network request.
import { useState } from "react";
import { portraitSeed } from "./contacts.ts";
import s from "./home.module.css";

const white = "#fffaf0";
const cheek = "#ff9893";
const ink = "#382839";
function Face({ bunny, seed }: { bunny: boolean; seed: number }) {
	const shape = bunny ? 7 : seed % 7;
	const tone = bunny ? 0 : ((seed >>> 10) % 36) - 18;
	return (
		<svg aria-hidden="true" viewBox="0 0 72 72" fill={ink} style={{ filter: `hue-rotate(${tone}deg)` }}>
			<rect
				width="72"
				height="72"
				fill={["#82d6da", "#ffbeab", "#90ceac", "#ffcf79", "#a7bfeb", "#99d3f2", "#c4b2f3", "#b4c9ff"][shape]}
			/>
			{shape === 0 && (
				<>
					<path fill={white} d="M6 73Q6 21 37 21T68 73" />
					<ellipse cx="36" cy="51" rx="13" ry="9" fill="#dfedfa" />
					<path d="M31 47q5-3 10 0q-5 9-10 0Z" />
					<path d="m10 46 10 2m-11 5 11-1m42-6-10 2m11 5-11-1" stroke={ink} strokeWidth="1.6" />
				</>
			)}
			{shape === 1 && (
				<>
					<path fill="#3c324d" d="M6 76V19Q6 5 27 24Q36 22 45 24Q66 5 66 19V76" />
					<path fill="#ff988d" d="M12 22v9l8-6zm48 0v9l-8-6z" />
					<path fill={white} d="M36 39q-4 9-16 13Q8 60 18 75h36q10-15-2-23-12-4-16-13" />
					<path fill={cheek} d="M32 48h8l-4 4z" />
					<ellipse cx="22" cy="42" rx="6" ry="7" fill="#ffdf73" />
					<ellipse cx="50" cy="42" rx="6" ry="7" fill="#ffdf73" />
				</>
			)}
			{shape === 2 && (
				<>
					<g fill="#965439">
						<circle cx="15" cy="25" r="11" />
						<circle cx="57" cy="25" r="11" />
						<path d="M6 72V42c0-32 60-32 60 0v30" />
					</g>
					<ellipse fill="#ffe2b3" cx="36" cy="51" rx="13" ry="10" />
					<ellipse cx="36" cy="47" rx="5" ry="3.4" />
					<path
						d="M36 50v3m-5 1q2 3 5-1 3 4 5 1"
						fill="none"
						stroke={ink}
						strokeWidth="1.6"
						strokeLinecap="round"
					/>
					<path d="M36 20Q18 16 24 5q12 2 12 15q-1-13 12-12-1 11-12 12" fill="#237358" />
				</>
			)}
			{shape === 3 && (
				<>
					<path d="M9 32L8 9Q10 4 27 20Q36 17 45 20Q62 4 64 9L63 32Q75 57 49 72H23Q-3 57 9 32" fill="#ed632a" />
					<path d="m13 17 2 13 8-7zm46 0-2 13-8-7z" fill="#7a3946" />
					<path d="M2 36Q24 33 36 51Q48 33 70 36Q67 75 36 75T2 36" fill={white} />
					<path d="M30 49Q36 46 42 49q-6 10-12 0" />
					<path d="M31 56q5 5 10 0" stroke={ink} strokeWidth="1.7" fill="none" strokeLinecap="round" />
				</>
			)}
			{shape === 4 && (
				<>
					<path fill="#ffb526" d="M5 76V49Q4 21 32 20L25 12q10-5 13 5q9-10 12-5l-7 9q26 4 24 28v27" />
					<path d="M25 50q11-11 22 0-11 12-22 0" fill="#e7572c" />
				</>
			)}
			{shape === 5 && (
				<>
					<path fill="#203851" d="M5 74Q0 14 36 14T67 74" />
					<path fill={white} d="M12 69V47c0-26 23-22 24-11 1-11 24-15 24 11v22" />
					<path d="M29 48q7-6 14 0l-7 7z" fill="#ff9228" />
					<path d="M9 57q27 11 54 0v10q-27 11-54 0" fill="#f95b61" />
					<path d="M30 15Q25 4 35 12 37 3 42 15" fill="#203851" />
				</>
			)}
			{shape === 6 && (
				<>
					<path d="M7 72V15Q22 15 26 22Q36 19 46 22Q50 15 65 15V72" fill="#654993" />
					<path fill={white} d="M36 36C13 2-8 52 36 63 80 52 59 2 36 36" />
					<path d="m30 46 6-4 6 4-6 9z" fill="#ef862a" />
					<path d="M36 4q1 9 10 10-9 1-10 10-1-9-10-10 9-1 10-10" fill="#ffdf78" />
				</>
			)}
			{shape === 7 && (
				<>
					<path
						d="M16 32C2 0 26-6 31 27H41C46-6 70 0 56 32Q66 38 64 52Q60 67 36 67T8 52Q6 38 16 32"
						fill={white}
					/>
					<path d="M21 28Q13 9 19 10T26 27m25 1q8-19 2-18t-7 17" fill="#ffafa8" />
					<path d="M30 52q3 5 6 0 3 5 6 0" fill="none" stroke={ink} strokeLinecap="round" strokeWidth="2.4" />
				</>
			)}
			{[22, 50].map((x) => (
				<g key={x}>
					<ellipse cx={x} cy={shape === 7 ? 45 : 41} rx={shape === 6 ? 6 : 3.3} ry={shape === 6 ? 7 : 4.2} />
					<circle cx={x + 1} cy={shape === 7 ? 43 : 39} r={shape === 6 ? 2 : 1.2} fill="white" />
					{shape !== 1 && shape !== 2 && (
						<ellipse
							cx={x < 30 ? 17 : 55}
							cy={shape === 7 ? 52 : 49}
							rx="4.8"
							ry="2.7"
							fill={cheek}
							opacity=".8"
						/>
					)}
				</g>
			))}
		</svg>
	);
}

export function Portrait({ id, src, bunny = false }: { id: string; src?: string; bunny?: boolean }) {
	const [bad, failed] = useState<string>();
	return (
		<span className={"tone-avatar " + s.portrait} aria-hidden="true">
			{src && src !== bad ? (
				<img alt="" src={src} onError={() => failed(src)} />
			) : (
				<Face seed={portraitSeed(id)} bunny={bunny} />
			)}
		</span>
	);
}
