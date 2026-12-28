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

const overlay = document.querySelector("#overlay");
const resume = () => window.__ikemenResumeAudio?.();
window.addEventListener("pointerdown", resume, {signal:events.signal});
window.addEventListener("keydown", resume, {signal:events.signal});
window.__ikemenBuild = "web-89650ca-b1f20acfbf-cpu1";

const difficulty = document.querySelector("#difficulty");
const cpuChoices = Array.from(difficulty.querySelectorAll("input"));
const cpuKey = "ikemen:demo:difficulty:" + new URL(".", location.href).pathname;

function selectedCPU() {
	return cpuChoices.find(input => input.checked).value;
}

let preference = null;
try {
	preference = localStorage.getItem(cpuKey);
} catch { /* Storage can be disabled. */ }
const savedCPU = cpuChoices.find(input => input.value === preference);
if (savedCPU) savedCPU.checked = true;

difficulty.addEventListener("change", () => {
	try {
		localStorage.setItem(cpuKey, selectedCPU());
	} catch { /* The choice still applies to this game. */ }
});

async function run() {
	difficulty.disabled = true;
	play.hidden = true;
	meter.hidden = false;
	statusText.textContent = "Loading the game…";
	if (!window.WebAssembly || !window.WebGL2RenderingContext || !window.DecompressionStream) {
		throw Error("Use a browser with WebAssembly, WebGL 2 and DecompressionStream.");
	}
	const go = new Go();
	go.argv = ["ikemen", "-windowed", "-width", "960", "-height", "540"];
	overlay.dataset.busy = "";
	const [result] = await Promise.all([
		fetch("ikemen.wasm").then(async response => {
			if (!response.ok) throw Error("The engine could not be downloaded.");
			if (response.headers.get("content-type") === "application/wasm" && WebAssembly.instantiateStreaming) {
				return WebAssembly.instantiateStreaming(response, go.importObject);
			}
			return WebAssembly.instantiate(await response.arrayBuffer(), go.importObject);
		}),
		mountZip("content.zip?v=" + window.__ikemenBuild, "/ikemen", (done, total) => {
			if (total) progress.style.width = Math.min(85, done / total * 85) + "%";
		})
	]);
	const custom = await window.__ikemenLoader.applyStoredOverlay(
		text => { statusText.textContent = text; },
		frac => { progress.style.width = (85 + 14 * frac) + "%"; }
	);
	if (!custom) {
		const config = await window.__ikemenLoader.demoConfig(selectedCPU());
		go.argv.push("-config", config);
	}
	process.chdir("/ikemen");
	progress.style.width = "100%";
	statusText.textContent = "Opening the title screen…";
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
	overlay.classList.add("hidden");
	document.body.classList.add("playing");
	await go.run(result.instance);
	if (exitCode !== 0) throw Error("Unexpected engine exit");
	statusText.textContent = "Game closed";
}

function start() {
	if (play.hidden) return;
	if (play.dataset.restart) {
		history.replaceState(null, "", "#play-" + selectedCPU());
		location.reload();
		return;
	}
	run().then(() => {
		play.querySelector("span").textContent = "Play again";
	}).catch(err => {
		console.error(err);
		statusText.textContent = "Unable to start. Check WebGL 2 support or reset your custom game.";
		play.querySelector("span").textContent = "Retry";
	}).finally(() => {
		document.body.classList.remove("playing");
		delete overlay.dataset.busy;
		overlay.classList.remove("hidden");
		if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
		meter.hidden = true;
		play.dataset.restart = "menu";
		difficulty.disabled = false;
		play.hidden = false;
	});
}

play.addEventListener("click", start);
window.addEventListener("keydown", event => {
	if (event.key === "Enter" && !event.repeat && event.target === document.body) start();
});
const replayCPU = cpuChoices.find(input => location.hash === "#play-" + input.value);
if (location.hash === "#play" || replayCPU) {
	if (replayCPU) replayCPU.checked = true;
	history.replaceState(null, "", location.pathname);
	window.addEventListener("load", start, {once:true});
}
