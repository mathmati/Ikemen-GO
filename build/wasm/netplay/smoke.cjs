// Run against a trusted local WebRTC package with playwright-core installed.
"use strict";
const {chromium} = require("playwright-core");
const {spawn} = require("node:child_process");
const {once} = require("node:events");
const path = require("node:path");
const assert = require("node:assert/strict");

const dir = path.resolve(process.argv[2] || "bin/Ikemen_GO-WebRTC");
const browsers = [];
const pages = [];
const errors = [];

// Observe the input frames and their delayed checksums in the PR #4 packet
// format. Hold the host's outgoing packets in order during one input change.
function observe() {
	const state = window.capture = {last: -1, checks: {}, buttons: {}, hold: 0, delayed: 0};
	const send = RTCDataChannel.prototype.send;
	RTCDataChannel.prototype.send = function (data) {
		if (this.label === "ggpo") {
			const b = new Uint8Array(data);
			if (b[4] === 3) {
				const pos = 6 + 5 * b[5];
				const view = new DataView(b.buffer);
				const count = b[pos + 16] / 8;
				if (count && b[pos + 15] === 8) {
					const first = view.getUint32(pos);
					const last = first + count - 1;
					state.last = Math.max(state.last, last);
					state.checks[last] = view.getUint32(pos + 9);
					for (let i = 0; i < count; i++) {
						state.buttons[first + i] = view.getUint16(pos + 17 + 8 * i, true);
					}
				}
			}
			if (state.hold) {
				state.delayed++;
				state.queue.push(data.slice());
				return;
			}
		}
		return send.call(this, data);
	};
	window.holdPackets = ms => {
		state.hold = 1;
		state.queue = [];
		setTimeout(() => {
			state.hold = 0;
			const channel = window.__ikemenPeer.rollback.dc;
			for (const data of state.queue) send.call(channel, data);
			delete state.queue;
		}, ms);
	};
}

async function open(url, index) {
	const browser = await chromium.launch({headless: true, args: [
		"--enable-unsafe-swiftshader", "--use-angle=swiftshader", "--disable-background-timer-throttling",
		"--disable-renderer-backgrounding", "--disable-backgrounding-occluded-windows",
		"--allow-loopback-in-peer-connection", "--autoplay-policy=no-user-gesture-required"
	]});
	browsers.push(browser);
	const page = await browser.newPage({viewport: {width: 720, height: 540}});
	pages.push(page);
	page.setDefaultTimeout(90000);
	page.on("pageerror", err => errors.push([index, err.message]));
	page.on("console", msg => {
		if (/EventCodeDesync|panic:|fatal error:|Synchronization error|Go program has already exited/.test(msg.text())) {
			errors.push([index, msg.text().slice(0, 140)]);
		}
	});
	await page.addInitScript(observe);
	await page.goto(url);
}

async function hostRoom() {
	const [host] = pages;
	await host.getByRole("button", {name: "Host match"}).click();
	await host.waitForFunction(() => document.querySelector("output")?.textContent);
	return host.locator("output").textContent();
}

async function checkMismatch(file) {
	const [, guest] = pages;
	const offers = [];
	const observeRequest = r => {
		if (new URL(r.url()).pathname === "/offer/post") offers.push(r.url());
	};
	guest.on("request", observeRequest);
	await guest.locator("#host-match").waitFor();
	await Promise.all([guest.waitForEvent("domcontentloaded"), guest.locator('input[type="file"]').setInputFiles(file)]);
	await guest.locator("#host-match").waitFor();
	const code = await hostRoom();
	await guest.getByLabel("Room code").fill(code);
	await guest.getByRole("button", {name: "Join match"}).click();
	await guest.waitForFunction(() => document.querySelector("#error").textContent || capture.last >= 0);
	assert.match(await guest.locator("#error").textContent(), /No room found for these game files/);
	assert.equal(await guest.evaluate(() => capture.last), -1);
	assert.equal(offers.length, 0);
	guest.off("request", observeRequest);
	await Promise.all([guest.waitForEvent("domcontentloaded"), guest.locator("#loader-reset").click()]);
	await guest.locator("#host-match").waitFor();
	console.log("Mismatched game rejected before WebRTC offer, restored stock game");
	return code;
}

async function connect(code) {
	const [, guest] = pages;
	await guest.getByLabel("Room code").fill(code || await hostRoom());
	await guest.getByRole("button", {name: "Join match"}).click();
	await Promise.all(pages.map(async page => {
		await page.waitForFunction(() => capture.last > 80 || document.querySelector("#error").textContent);
		assert.equal(await page.locator("#error").textContent(), "");
		assert.deepEqual(await page.evaluate(() => {
			const {control, rollback} = window.__ikemenPeer;
			return [control.dc.ordered, rollback.dc.ordered, rollback.dc.maxRetransmits];
		}), [true, false, 0]);
	}));
	console.log("Both peers running");
}

async function finish() {
	await Promise.all(pages.map(page => page.waitForFunction(() =>
		window.__ikemenBootLog.at(-1)?.includes("Engine exited") || document.querySelector("#error").textContent,
		null, {timeout: 180000})));
	await Promise.all(pages.map(page => page.waitForFunction(() =>
		["control", "rollback"].every(k => window.__ikemenPeer[k].dc.readyState === "closed"))));
	assert.deepEqual(errors, []);
	return Promise.all(pages.map(page => page.evaluate(async () => ({
		...capture,
		end: document.querySelector("#status").textContent,
		exit: window.__ikemenBootLog.at(-1),
		log: (await window.__ikemenLoader.readFile("/ikemen/save/webrtc.txt").catch(() => ""))
			.replace(/table: 0x[0-9a-f]+/gi, "table")
	}))));
}

async function lobby() {
	await Promise.all(pages.map(page => page.getByRole("button", {name: "Return to lobby"}).click()));
	await Promise.all(pages.map(page => page.locator("#host-match").waitFor()));
}

async function match(lag, code) {
	await connect(code);
	const [p1, p2] = pages;
	const tick = n => Promise.all(pages.map(p => p.waitForFunction(f => capture.last >= f, n)));
	await tick(300);
	if (lag) await p1.evaluate(() => window.holdPackets(120));
	await Promise.all([p1.keyboard.down("ArrowRight"), p2.keyboard.down("ArrowLeft")]);
	await tick(400);
	await Promise.all([p1.keyboard.up("ArrowRight"), p2.keyboard.up("ArrowLeft")]);
	for (const key of ["z", "x", "c", "z"]) {
		await p1.keyboard.down(key);
		await p1.waitForTimeout(175);
		await p1.keyboard.up(key);
		await p1.waitForTimeout(210);
	}
	const [a, b] = await finish();
	console.log("Match", [a.end, b.end], "last frames", a.last, b.last, "held packets", a.delayed);
	for (const peer of [a, b]) {
		assert.equal(peer.exit, "Engine exited with code 0");
		assert.match(peer.end, /^Match finished/);
		assert(Object.values(peer.buttons).some(v => v !== 0));
		assert.match(peer.log, /"WinSide"/);
	}
	if (lag) {
		assert(a.delayed > 0);
		assert.match(b.end, /[1-9]\d* rollbacks?/);
	}
	assert.equal(a.log, b.log, "match reports differ after removing Lua table addresses");
	assert.equal(a.last, b.last);
	const frames = Object.keys(a.checks);
	assert(frames.length > 450);
	assert(frames.filter(f => a.checks[f] !== 0).length > 400);
	assert.deepEqual(a.checks, b.checks);
	const winner = a.log.match(/"WinSide"\] => (-?\d+)/);
	assert(winner, "missing winner");
	console.log("Matching checksums", frames.length, "nonzero", frames.filter(f => a.checks[f] !== 0).length,
		"outcome", ["draw", "P1", "P2"][Number(winner[1]) + 1]);
}

async function main() {
	const name = process.platform === "win32" ? "lobby.exe" : "lobby";
	const server = spawn(path.join(dir, name), ["-port", "0"], {cwd: dir, windowsHide: true});
	try {
		const url = (await once(server.stdout, "data"))[0].toString().trim();
		assert.match(url, /^http:\/\/127\.0\.0\.1:\d+$/);
		for (let i = 0; i < 2; i++) await open(url, i);
		const code = process.argv[3] ? await checkMismatch(process.argv[3]) : undefined;
		await match(true, code);
		await lobby();
		await connect();
		await pages[1].getByRole("button", {name: "Leave match"}).click();
		const stopped = await finish();
		console.log("Disconnect", stopped.map(p => [p.end, p.exit]));
		for (const p of stopped) {
			assert.match(p.end, /^Match interrupted/);
			assert.equal(p.exit, "Engine exited with code 0");
		}
		await lobby();
		await match(false);
		console.log("PASS match, disconnect, fresh room and rematch");
	} finally {
		server.kill();
		await Promise.all(browsers.map(b => b.close()));
	}
}
main().catch(err => {
	console.error(String(err.stack).slice(0, 1000));
	process.exitCode = 1;
});
