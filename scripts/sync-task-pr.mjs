// Explicit operator command. The coordinator and the model never receive GitHub credentials.
import { execFileSync } from "node:child_process";
import { randomUUID } from "node:crypto";
import { mkdirSync, renameSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { pathToFileURL } from "node:url";

const repository = "lmy414/RoamBlocks";
export function saveReceipt(dir, pr) {
	const db = new DatabaseSync(join(dir, "tasks.sqlite"), {readOnly:true});
	let tasks;
	try {
		tasks = JSON.parse(db.prepare("SELECT data FROM book WHERE id=1").get().data).tasks;
	} finally {
		db.close();
	}
	const matches = tasks.filter(t=>t.delivery?.branch && t.delivery.branch===pr.headRefName && t.delivery.head===pr.headRefOid);
	const task=matches[0];
	if(matches.length!==1 || !/^[0-9a-f-]{36}$/.test(task.id) ||
		pr.state!=="MERGED" || pr.baseRefName!=="main" || pr.url!=="https://github.com/"+repository+"/pull/"+pr.number ||
		!task.delivery.issues.every(i=>pr.closingIssuesReferences.some(v=>v.url==="https://github.com/"+repository+"/issues/"+i)))
		throw Error("没有唯一匹配的任务、Issue 和已合并 PR");
	const folder=join(dir,"merged-pr");
	mkdirSync(folder,{recursive:true});
	const pending=join(folder,randomUUID()+".tmp");
	writeFileSync(pending, JSON.stringify(pr),{flag:"wx",mode:0o600});
	renameSync(pending,join(folder,task.id+".json"));
	return task.id;
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
	const number=process.argv[2];
	if(!/^[1-9]\d*$/.test(number)) throw Error("请提供 PR 编号");
	const root=resolve(import.meta.dirname,"..");
	const dir=join(root,".local","pi-roam","roamblocks");
	const options={cwd:root,encoding:"utf8",timeout:30000,windowsHide:true};
	const fields="number,url,state,headRefName,headRefOid,baseRefName,mergeCommit,closingIssuesReferences";
	const pr=JSON.parse(execFileSync("gh",["pr","view",number,"--repo",repository,"--json",fields],options));
	if(pr.number!==Number(number)||pr.state!=="MERGED") throw Error("PR 尚未合并");
	// Only advance the remote-tracking ref. Never switch, pull, reset or merge a working checkout.
	execFileSync("git",["fetch","--no-tags","--no-recurse-submodules","https://github.com/"+repository+".git","refs/heads/main:refs/remotes/origin/main"],options);
	saveReceipt(dir,pr);
	console.log("已同步 PR #"+number+"，验收后由协调服务核对实际提交并回收。");
}
