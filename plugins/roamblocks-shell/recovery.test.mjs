import assert from 'node:assert/strict';
import test from 'node:test';
import { canReopen, repairArea } from './recovery.ts';
const part = 'pi.subagents.pane';
test('only menu panes with a default route reopen', () => {
	const entries = [{part}, {part:'files'}];
	assert.equal(canReopen(part, entries), false);
	assert.equal(canReopen('unknown', entries), false);
	assert.equal(canReopen('files', entries), true);
});
test('remove only the empty pane, once', () => {
	const pane = `side:${part}`;
	const valid = {[`${pane}/abc`]: {kind:'part', part, piece:['abc']}};
	const views = {...valid, [pane]:{kind:'part', part, piece:[]}};
	const raw = JSON.stringify({version:1, value:{views}});
	const fixed = repairArea(raw);
	assert.deepEqual(JSON.parse(fixed).value.views, valid);
	assert.equal(repairArea(fixed), undefined);
	assert.equal(repairArea(JSON.stringify({version:2, value:{views}})), undefined);
});
test('repair the current session on startup, leave other layouts alone', async t => {
	const { repairCurrentArea } = await import('./recovery.ts');
	const session = '0'.repeat(36);
	const key = `pi.page-slot:person:pi.coding.area:${session}`;
	const raw = JSON.stringify({version:1,value:{views:{[`side:${part}`]:{kind:'part',part,piece:[]}}}});
	const values = new Map([[key,raw],[key+'other',raw]]);
	let url;
	const mocks = {
		location:{pathname:`/w/${session}/-/~side/${part}`,search:'?app=test',hash:''},
		history:{replaceState:(_,__,next)=>{url=next;}},
		localStorage:{length:2,key:i=>[...values.keys()][i],getItem:k=>values.get(k),setItem:(k,v)=>values.set(k,v)},
	};
	for (const [k,v] of Object.entries(mocks)) {
		const old = Object.getOwnPropertyDescriptor(globalThis,k);
		Object.defineProperty(globalThis,k,{configurable:true,value:v});
		t.after(()=>old ? Object.defineProperty(globalThis,k,old) : delete globalThis[k]);
	}
	repairCurrentArea();
	assert.equal(url,`/w/${session}?app=test`);
	assert.equal(values.get(key+'other'),raw);
	assert.deepEqual(JSON.parse(values.get(key)).value.views,{});
});
test('project start: repair a different session without touching drafts or other people', async t => {
	const { repairSavedAreas } = await import('./recovery.ts');
	const raw = JSON.stringify({version:1,value:{views:{[`side:${part}`]:{kind:'part',part,piece:[]}}}});
	const key = 'pi.page-slot:owner:pi.coding.area:another-session';
	const values = new Map([[key+'corrupt',`side:${part}`],[key,raw],[key.replace('owner','other'),raw],[key.replace('area','draft'),raw]]);
	const old = Object.getOwnPropertyDescriptor(globalThis,'localStorage');
	const writes = [];
	Object.defineProperty(globalThis,'localStorage',{configurable:true,value:{length:values.size,key:i=>[...values.keys()][i],getItem:k=>values.get(k),setItem:(k,v)=>{writes.push(k);values.set(k,v);}}});
	t.after(()=>old ? Object.defineProperty(globalThis,'localStorage',old) : delete globalThis.localStorage);
	repairSavedAreas('owner');
	repairSavedAreas('owner');
	assert.deepEqual(writes,[key]);
	assert.deepEqual(JSON.parse(values.get(key)).value.views,{});
});
