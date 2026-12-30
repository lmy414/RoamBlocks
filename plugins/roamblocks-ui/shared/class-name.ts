import { recipeNames } from "./recipe-names.ts";

export function classes(local: string, extra?: string) {
	return extra ? `${local} ${extra}` : local;
}

export function recipeClass(scope: string, recipes: Readonly<Record<string, string>>, name: string, extra?: string) {
	if (!recipeNames.has(name)) return classes(scope, extra);
	const key = `tone-${name}`;
	// Pi's test Proxy answers reads even when the key is absent. Reject inherited
	// properties while allowing that virtual class and normal CSS module exports.
	if (key in recipes && !Object.hasOwn(recipes, key)) return classes(scope, extra);
	const recipe = recipes[key];
	return classes(typeof recipe === "string" && recipe ? `${scope} ${recipe}` : scope, extra);
}
