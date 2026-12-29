// Start only the loopback host from a trusted Windows test kit.
// Run with playwright-core installed and Chrome available.
"use strict";
const assert = require("node:assert/strict");
const {spawn} = require("node:child_process");
const {createInterface} = require("node:readline");
const path = require("node:path");
const {chromium} = require("playwright-core");

const kit = path.resolve(process.argv[2] || "Ikemen-Quick-Match");
const quick = process.argv.includes("--quick");
const timing = process.argv.includes("--timing");
const recovery = process.argv.includes("--recovery");
const relay = process.argv.includes("--relay");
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
	const browser = await chromium.launch({
		channel:"chrome", args:["--use-angle=swiftshader","--enable-unsafe-swiftshader"],
		ignoreDefaultArgs:timing ? ["--disable-background-timer-throttling",
			"--disable-backgrounding-occluded-windows","--disable-renderer-backgrounding"] : []
	});
	browsers.push(browser);
	const context = await browser.newContext(mobile ? {isMobile:true,hasTouch:true,viewport:{width:390,height:844}} : {});
	const page = await context.newPage();
	page.setDefaultTimeout(30000);
	page.on("pageerror", e=>errors.push(e.name));
	if (relay && mobile) {
		await page.addInitScript(()=>{window.RTCPeerConnection=class {constructor(){throw Error("Test relay fallback")}}});
	}
	await page.goto(link,{waitUntil:"commit"});
	await page.waitForSelector("#room-controls");
	return page;
}

// Observe the input frame in GGPO PR #4 packets. The same bridge feeds
// direct and relay games. Count frame numbers rather than packet arrivals.
async function checkBackground(player,watcher) {
	await player.evaluate(()=>{
		const port=window.__ikemenPeer.rollback, send=port.send;
		window.paints=0;
		requestAnimationFrame(function paint(){ window.paints++; requestAnimationFrame(paint); });
		window.lastInputFrame=-1;
		port.send=function(bytes){
			const data=new Uint8Array(bytes);
			const offset=6+5*data[5];
			if(data[4]===3 && data[offset+15]===8 && data[offset+16]){
				const last=new DataView(data.buffer).getUint32(offset)+data[offset+16]/8-1;
				window.lastInputFrame=Math.max(window.lastInputFrame,last);
			}
			return send.call(this,bytes);
		};
	});
	await player.waitForFunction(()=>window.lastInputFrame>=100);
	const session=await player.context().newCDPSession(player);
	await session.send("Emulation.setFocusEmulationEnabled",{enabled:false});
	const other=await player.context().newPage();
	try {
		await other.bringToFront();
		const sample=()=>player.evaluate(()=>({hidden:document.hidden,frame:lastInputFrame,paints,t:performance.now()}));
		await new Promise(resolve=>setTimeout(resolve,250));
		await watcher.evaluate(()=>{
			window.pictures=0;
			document.getElementById("picture").addEventListener("load",()=>window.pictures++);
		});
		const before=await sample();
		await new Promise(resolve=>setTimeout(resolve,3500));
		const after=await sample();
		const frames=after.paints-before.paints;
		console.log("Background animation callbacks",frames,"hidden",before.hidden,after.hidden);
		assert(frames<10,"Chrome kept rendering the test window");
		const fps=1000*(after.frame-before.frame)/(after.t-before.t);
		console.log("Background player",fps.toFixed(1),"game frames per second");
		assert(fps>25,"Match stalled in a hidden tab");
		const pictures=await watcher.evaluate(()=>window.pictures);
		console.log("Spectator received",pictures,"frames during the background check");
		assert(pictures>=8,"The spectator feed stalled in a hidden tab");
	} finally {
		await player.bringToFront();
		await other.close();
		await session.detach();
	}
}

// Cancel before both rosters are ready. Both clients must be able to
// enter a new search immediately, even though the old offer is recent.
async function cancelLoad(owner,guest) {
	await guest.evaluate(()=>{
		window.prefetchLazy=()=>new Promise(()=>{});
	});
	await owner.click("#find");
	await guest.tap("#find");
	await guest.waitForSelector("#cancel-load");
	await guest.tap("#cancel-load");
	await guest.waitForSelector("#room-controls");
	await owner.waitForSelector("#find");
	await owner.click("#find");
	await guest.tap("#find");
	await owner.waitForSelector("#leave");
	await guest.waitForSelector("#leave");
	await guest.tap("#leave");
	await Promise.all([owner,guest].map(async p=>{
		await p.click("#home");
		await p.waitForSelector("#room-controls");
	}));
}

// Drop one request before delivery and the other player's reply after
// delivery. Retrying must produce exactly one confirmed result.
async function dropResult(p,afterDelivery) {
	await p.evaluate(after=>{
		const send=window.fetch;
		window.submissions=0;
		window.fetch=async (url,options)=>{
			if(String(url).includes("action=result") && ++window.submissions===1) {
				if(after) await send(url,options);
				throw new TypeError("Test connection loss");
			}
			return send(url,options);
		};
	},afterDelivery);
}

// Exercise a fresh quick match and its rematch through the same buttons
// used on desktop and mobile. Watch each game from a separate profile.
async function quickMatches(owner,guest,watcher) {
	const fighters=[owner,guest];
	let searches=0, lost=false, recovered=false;
	for(const p of fighters) p.on("request",r=>{
		if (new URL(r.url()).pathname==="/find") searches++;
	});
	await watcher.evaluate(()=>{
		const Socket=window.WebSocket;
		window.pictures=0;
		window.WebSocket=class extends Socket {
			constructor(...args) {
				super(...args);
				if(new URL(this.url).pathname==="/watch") window.videoSocket=this;
			}
		};
		document.getElementById("picture").addEventListener("load",()=>window.pictures++);
	});
	await owner.click("#find");
	await guest.tap("#find");
	for (let game=1;game<=2;game++) {
		await Promise.all(fighters.map(p=>p.waitForSelector("#leave")));
		if(relay) for (const p of fighters) assert.equal(await p.getAttribute("body","data-transport"),"relay");
		await watcher.click("#streams button");
		await watcher.waitForFunction(()=>document.querySelector("#picture").naturalWidth===480);
		if(game===1) {
			if(timing) {
				const host=await owner.getAttribute("body","data-role")==="P1" ? owner : guest;
				await checkBackground(host,watcher);
			}
			await watcher.evaluate(()=>{
				window.previousVideo=window.videoSocket;
				window.previousVideo.close();
				window.pictures=0;
			});
			await watcher.waitForFunction(()=>videoSocket!==previousVideo && pictures>=4,null,{timeout:12000});
		}
		await owner.keyboard.press("ArrowRight",{delay:700});
		await guest.keyboard.press("x",{delay:150});
		await Promise.all(fighters.map(async p=>{
			await p.waitForSelector("#rematch",{timeout:90000});
			const rows=await p.evaluate(()=>fetch("/standings").then(r=>r.json()).then(s=>s.Rows));
			assert.equal(rows.length,2);
			for(const r of rows) assert.equal(r.Wins+r.Draws+r.Losses,game);
		}));
		await watcher.waitForSelector("#spectator",{state:"hidden"});
		if(game===1) {
			// Drop the first reply carrying the new ticket. The host must
			// issue that exact reservation again without requeueing either seat.
			let ticket;
			await guest.route("**/duel?*action=rematch",async route=>{
				const response=await route.fetch();
				const {Next}=await response.json();
				if(Next && !lost) {
					ticket=Next;
					lost=true;
					await route.abort();
					return;
				}
				if(lost) recovered=Next===ticket;
				await route.fulfill({response});
			});
			await owner.click("#rematch");
			await guest.tap("#rematch");
		}
	}
	assert(lost && recovered);
	assert.equal(searches,2);
	await owner.click("#rematch");
	await owner.click("#rematch");
	await owner.waitForFunction(()=>document.querySelector("#intro").textContent.includes("cancelled"));
	await Promise.all(fighters.map(async p=>{
		await p.click("#home");
		await p.waitForSelector("#find");
	}));
	assert.deepEqual(errors,[]);
	console.log("PASS spectator reconnect, confirmed rematch, lost reply, cancellation and lobby return");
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
	if (recovery) {
		await cancelLoad(owner,guest);
		await dropResult(owner,true);
		await dropResult(guest,false);
	}
	for (const p of [owner,guest]) await p.check("#share");
	if (quick) return quickMatches(owner,guest,watcher);
	await owner.click("#new-cup summary");
	await owner.selectOption("#mode","knockout");
	await owner.click("#create");
	await owner.click("#register");
	await guest.tap("#register");
	await owner.click("#start");
	await owner.click("#ready");
	// One failed WebRTC setup should release the peer from signalling.
	let relayHint=false;
	if (relay) owner.on("response",r=>{
		if (r.headers()["x-ikemen-relay"]==="1") relayHint=true;
	});
	await guest.tap("#ready");
	await Promise.all([owner,guest].map(async p=>{
		await p.waitForSelector("#match-load");
		assert((await p.textContent("#load-one")).length>0);
		assert((await p.textContent("#load-phase")).length>0);
		assert(await p.isVisible("#cancel-load"));
		await p.waitForSelector("#leave");
		assert(await p.isHidden("#match-load"));
	}));
	await watcher.click("#streams button");
	await watcher.waitForFunction(()=>document.querySelector("#picture").naturalWidth===480);
	if (timing) {
		const publisher=await owner.getAttribute("body","data-role")==="P1" ? owner : guest;
		await checkBackground(publisher,watcher);
	}
	await watcher.click("#room-chat > summary");
	await watcher.fill("#room-text","Good luck!");
	await watcher.click("#send-room");
	await watcher.waitForSelector("#room-lines li");
	if (relay) {
		assert(relayHint,"The other player waited for the WebRTC timeout");
		assert.equal(await owner.getAttribute("body","data-transport"),"relay");
	}

	await owner.keyboard.down("ArrowRight");
	await owner.waitForTimeout(1250);
	await owner.keyboard.up("ArrowRight");
	await owner.keyboard.press("x",{delay:160});
	await Promise.all([owner,guest].map(async p=>{
		await p.waitForFunction(()=>document.querySelector("#score-note").textContent.startsWith("Result confirmed"),null,{timeout:120000});
		if (recovery) {
			assert.equal(await p.evaluate(()=>window.submissions),2);
			const rows=await p.evaluate(()=>fetch("/standings").then(r=>r.json()).then(s=>s.Rows));
			assert.equal(rows.length,2);
			for(const row of rows) assert.equal(row.Wins+row.Draws+row.Losses,1);
		}
		await p.click("#home");
		await p.waitForSelector("#room-lines li",{state:"attached"});
		assert.match(await p.locator("#room-lines li").last().textContent(),/Good luck!/);
	}));
	await watcher.waitForSelector("#spectator",{state:"hidden"});
	// The video socket can close before the spectator's next room poll.
	// Wait for the score to arrive, then still check for duplicate results.
	await watcher.waitForFunction(()=>roomUI.state.Tournament?.Results?.length>0,null,{timeout:10000});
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
