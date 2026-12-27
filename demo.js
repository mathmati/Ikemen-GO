"use strict";

const play = document.querySelector("#play");
const meter = document.querySelector("#meter");
const statusText = document.querySelector("#status");
const progress = document.querySelector("#progress");
const events = new AbortController();
window.__ikemenEventSignal = events.signal;
window.__ikemenBootLog = [];

window.__ikemenToggleFullscreen = async () => {
	try {
		if (document.fullscreenElement) await document.exitFullscreen();
		else if (document.fullscreenEnabled) await document.documentElement.requestFullscreen();
	} catch {
		// Fullscreen availability depends on browser and display mode.
	}
};

async function readResult() {
	const call = (fn, ...args) => new Promise((resolve, reject) => {
		fs[fn](...args, (err, value) => err ? reject(err) : resolve(value));
	});
	const fd = await call("open", "/ikemen/result.txt", 0, 0);
	try {
		const data = new Uint8Array(4096);
		const n = await call("read", fd, data, 0, data.length, 0);
		const winner = new TextDecoder().decode(data.subarray(0, n)).match(/"WinSide"\] => (-?\d+)/);
		if (winner) return ["Draw", "You win", "CPU wins"][Number(winner[1]) + 1];
	} finally {
		await call("close", fd);
	}
}

async function run() {
	play.hidden = true;
	meter.hidden = false;
	statusText.textContent = "Loading the game…";
	if (!window.WebAssembly || !window.WebGL2RenderingContext || !window.DecompressionStream) {
		throw Error("Use a browser with WebAssembly, WebGL 2 and DecompressionStream.");
	}
	const go = new Go();
	go.argv = ["ikemen", "-windowed", "-width", "960", "-height", "540",
		"-nosound", "-nomusic", "-rounds", "1", "-time", "30", "-draws", "0",
		"-p1", "kfm", "-p2", "kfm", "-p2.pal", "2", "-p2.ai", "3",
		"-s", "stages/stage0.def", "-log", "result.txt"];
	const [result] = await Promise.all([
		fetch("ikemen.wasm").then(async response => {
			if (!response.ok) throw Error("The engine could not be downloaded.");
			if (response.headers.get("content-type") === "application/wasm" && WebAssembly.instantiateStreaming) {
				return WebAssembly.instantiateStreaming(response, go.importObject);
			}
			return WebAssembly.instantiate(await response.arrayBuffer(), go.importObject);
		}),
		mountZip("content.zip", "/ikemen", (done, total) => {
			if (total) progress.style.width = Math.min(75, done / total * 75) + "%";
		})
	]);
	process.chdir("/ikemen");
	progress.style.width = "100%";
	statusText.textContent = "Starting the round…";
	let exitCode = 0;
	go.exit = code => {
		exitCode = code;
		events.abort();
		delete window.__ikemenEventSignal;
		delete window.__ikemenResumeAudio;
		const audio = window.__ikemenAudioContext;
		delete window.__ikemenAudioContext;
		if (audio && audio.state !== "closed") audio.close().catch(() => {});
		const timers = go._scheduledTimeouts;
		if (timers instanceof Map) {
			for (const timer of timers.values()) clearTimeout(timer);
			timers.clear();
		}
	};
	document.body.classList.add("playing");
	await go.run(result.instance);
	if (exitCode !== 0) throw Error("The game stopped before the round finished.");
	const outcome = await readResult().catch(() => null);
	document.querySelector("#setting").textContent = outcome || "Match closed";
	statusText.textContent = "Kung Fu Man · Training Room";
}

function start() {
	if (play.hidden) return;
	if (play.dataset.restart) {
		if (play.dataset.restart === "round") history.replaceState(null, "", "#round");
		location.reload();
		return;
	}
	run().then(() => {
		play.querySelector("span").textContent = "Play again";
		play.dataset.restart = "round";
	}).catch(err => {
		console.error(err);
		play.dataset.restart = "reload";
		statusText.textContent = "Unable to start. Check your connection and WebGL 2 support.";
		play.querySelector("span").textContent = "Reload";
	}).finally(() => {
		document.body.classList.remove("playing");
		if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
		meter.hidden = true;
		play.hidden = false;
	});
}

play.addEventListener("click", start);
window.addEventListener("keydown", event => {
	if (event.key === "Enter" && !event.repeat && event.target === document.body) start();
});
if (location.hash === "#round") {
	history.replaceState(null, "", location.pathname);
	window.addEventListener("load", start, {once: true});
}
