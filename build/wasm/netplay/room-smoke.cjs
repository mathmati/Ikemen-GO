// Start only the loopback host from a trusted Windows test kit.
// Run with playwright-core installed and Chrome available.
"use strict";
const assert = require("node:assert/strict");
const {spawn} = require("node:child_process");
const {createInterface} = require("node:readline");
const path = require("node:path");
const {chromium} = require("playwright-core");

const kit = path.resolve(process.argv[2] || "Ikemen-Quick-Match");
const browsers = [];
const host = spawn(path.join(kit,"bin","invite.exe"),["-interactive"], {
	cwd:path.join(kit,"game"), windowsHide:true, stdio:["pipe","pipe","inherit"]
});
const output = createInterface({input:host.stdout});
const lines = output[Symbol.asyncIterator]();
async function readInvitation() {
	for (;;) {
		const row = await lines.next();
		if (row.done) throw Error("The local host closed before printing both invitations.");
		if (/^http:\/\/127\.0\.0\.1:\d+\/#[A-Z2-7]{52}$/.test(row.value)) return row.value;
	}
}
const errors = [];

async function join(link,mobile=false) {
	const browser = await chromium.launch({channel:"chrome",args:["--use-angle=swiftshader","--enable-unsafe-swiftshader"]});
	browsers.push(browser);
	const page = await browser.newPage(mobile ? {isMobile:true,hasTouch:true,viewport:{width:390,height:844}} : {});
	page.setDefaultTimeout(30000);
	page.on("pageerror", e=>errors.push(e.name));
	await page.goto(link,{waitUntil:"commit"});
	await page.waitForSelector("#room-controls");
	return page;
}

async function run() {
	host.stdin.write("1\n");
	const organiser = await readInvitation(), player = await readInvitation();
	assert(new URL(player).origin===new URL(organiser).origin && player!==organiser);
	const owner = await join(organiser), guest = await join(player,true), watcher = await join(player);
	assert.equal(await guest.isVisible("#host-settings"),false);
	assert(await owner.evaluate(()=>sessionStorage.getItem("quick-invite"))===player.split("#")[1]);
	await owner.click("#qr");
	await owner.waitForSelector("#save-card");
	assert((await owner.locator("#invite-code").evaluate(el=>el.width))>=900);
	await owner.click("#dismiss-card");
	await owner.click("#host-settings summary");
	await owner.selectOption("#duration","15");
	await owner.click("#set-rules");
	await owner.waitForFunction(()=>!document.querySelector("#host-settings").open);
	for (const p of [owner,guest]) await p.check("#share");
	await owner.click("#new-cup summary");
	await owner.selectOption("#mode","knockout");
	await owner.click("#create");
	await owner.click("#register");
	await guest.tap("#register");
	await owner.click("#start");
	await owner.click("#ready");
	await guest.tap("#ready");
	await watcher.click("#streams button");
	await watcher.waitForFunction(()=>document.querySelector("#picture").naturalWidth===480);
	await watcher.click("#room-chat > summary");
	await watcher.fill("#room-text","Good luck!");
	await watcher.click("#send-room");
	await watcher.waitForSelector("#room-lines li");
	await owner.waitForSelector("#leave");
	await owner.keyboard.down("ArrowRight");
	await owner.waitForTimeout(1250);
	await owner.keyboard.up("ArrowRight");
	await owner.keyboard.press("x",{delay:160});
	await Promise.all([owner,guest].map(async p=>{
		await p.waitForFunction(()=>document.querySelector("#score-note").textContent.startsWith("Result confirmed"),null,{timeout:120000});
		await p.click("#home");
		await p.waitForSelector("#room-lines li",{state:"attached"});
		assert.match(await p.locator("#room-lines li").last().textContent(),/Good luck!/);
	}));
	await watcher.waitForSelector("#spectator",{state:"hidden"});
	assert.equal(await watcher.evaluate(()=>roomUI.state.Tournament.Results.length),1);
	assert.deepEqual(errors,[]);
	console.log("PASS player invite, tournament, spectator, room chat, both reports and lobby return");
}

const timeout = setTimeout(()=>host.kill(),200000);
host.stdin.on("error",()=>{});
host.on("error",()=>console.error("Could not start the local kit. Check the extracted directory."));
run().catch(e=>{
	console.error(e.message.replace(/#[A-Z2-7]{52}/g,"#[redacted]"));
	process.exitCode = 1;
}).finally(async()=>{
	clearTimeout(timeout);
	output.close();
	if (host.stdin.writable) host.stdin.end("\n");
	await Promise.all(browsers.map(b=>b.close()));
});
