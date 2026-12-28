// This launcher is included only in the local WebRTC Quick VS build.
"use strict";

window.__ikemenLobby = async function (setStatus) {
	const content = await gameContentID("/ikemen");
	const tabs = window.__ikemenTabs;
	const {host, room, restart, panel} = tabs ? await tabs.ready(content) : await localRoom(setStatus);
	let pc;
	const abort = new AbortController();
	const channels = {};
	let id;
	let deleted = false;
	let stopped = false;
	let active = false;
	let interrupted = false;
	let restores = 0;
	const leave = document.createElement("button");
	leave.textContent = "Leave match";
	leave.id = "leave";
	leave.style.cssText = "position:fixed;top:8px;right:8px;z-index:50;color:white;background:#28282c;border:1px solid #666;border-radius:6px;padding:8px 12px";
	leave.onclick = () => {
		interrupted = true;
		leave.disabled = true;
		channels.control.dc.close();
	};
	const timeout = setTimeout(() => abort.abort(), 90000);
	const pause = () => new Promise(resolve => setTimeout(resolve, 60));
	const request = async (path, body, poll = false) => {
		const options = {signal: abort.signal, cache: "no-store"};
		if (body !== undefined) Object.assign(options, {method: "POST", body});
		for (;;) {
			const response = await fetch(path, options);
			if (response.ok) return response.text();
			if (response.status === 404 && path.startsWith("/lobby/join?")) {
				throw Error("No room found for these game files. Check the room code and load the same game as the host.");
			}
			if (!poll || response.status !== 404) throw Error("Lobby request failed (" + response.status + ")");
			await pause();
		}
	};
	function removeLobby() {
		if (!host || !id || deleted) return;
		deleted = true;
		fetch("/lobby/delete?id=" + encodeURIComponent(id), {keepalive: true}).catch(() => {});
	}
	function close() {
		if (stopped) return;
		stopped = true;
		leave.remove();
		clearTimeout(timeout);
		abort.abort();
		removeLobby();
		if (!pc) return;
		const ports = Object.values(channels);
		for (const port of ports) port.listen(null);
		for (const port of ports) port.dc.close();
		Promise.all(ports.map(port => port.closed)).then(() => pc.close());
		setTimeout(() => pc.close(), 1000);
	}
	window.addEventListener("pagehide", close, {once: true});
	function register(dc) {
		const name = dc.label === "ggpo" ? "rollback" : "control";
		if (channels[name] || !["ggpo", "ikemen-control"].includes(dc.label)) {
			dc.close();
			return;
		}
		dc.binaryType = "arraybuffer";
		let receive = null;
		const pending = [];
		const closed = new Promise(resolve => dc.addEventListener("close", resolve, {once: true}));
		dc.onmessage = ({data}) => {
			if (!(data instanceof ArrayBuffer) || data.byteLength > (name === "rollback" ? 4096 : 16384)) {
				dc.close();
				return;
			}
			const bytes = new Uint8Array(data);
			if (receive) receive(bytes);
			else if (pending.length < 256) pending.push(bytes);
			else dc.close();
		};
		dc.onclose = () => {
			if (active && !stopped && channels.rollback?.listening) interrupted = true;
			if (receive) receive();
		};
		channels[name] = {
			dc, closed,
			get listening() { return !!receive; },
			listen(fn) {
				receive = fn;
				if (!fn) {
					dc.onmessage = dc.onclose = null;
					return;
				}
				if (dc.readyState !== "open") return fn();
				for (const packet of pending.splice(0)) fn(packet);
			},
			send(bytes) {
				if (dc.readyState !== "open" || dc.bufferedAmount > 1048576) return false;
				try { dc.send(bytes); return true; } catch { return false; }
			}
		};
	}
	async function localDescription() {
		await pc.setLocalDescription();
		while (pc.iceGatheringState !== "complete") {
			abort.signal.throwIfAborted();
			await pause();
		}
		return JSON.stringify(pc.localDescription);
	}
	try {
		setStatus(host ? "Creating room…" : "Joining room…");
		let player;
		// Keep the visible code short. Different file sets cannot join the
		// same GGPO lobby or start the WebRTC offer exchange.
		if (!tabs && host) {
			const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ";
			const code = Array.from(crypto.getRandomValues(new Uint8Array(6)), n => letters[n % letters.length]).join("");
			id = await request("/lobby/hostWithId?id=" + code + "-" + content, "");
			panel.querySelector("output").textContent = code;
			setStatus("Enter this room code in the other browser.");
			while (!player) {
				const ids = JSON.parse(await request("/lobby/unregisteredPlayers?id=" + encodeURIComponent(id)));
				player = ids[0];
				if (!player) await pause();
			}
		} else if (!tabs) {
			id = room + "-" + content;
			player = JSON.parse(await request("/lobby/join?id=" + encodeURIComponent(id)));
		}
		pc = new RTCPeerConnection({iceServers: []});
		if (host) {
			pc.ondatachannel = event => register(event.channel);
		} else {
			register(pc.createDataChannel("ikemen-control"));
			register(pc.createDataChannel("ggpo", {ordered: false, maxRetransmits: 0}));
		}
		setStatus("Connecting players…");
		const query = "?lobby_id=" + encodeURIComponent(id) + "&player_id=" + player;
		if (tabs) {
			await tabs.exchange(pc, localDescription, abort.signal);
		} else if (host) {
			await pc.setRemoteDescription(JSON.parse(await request("/offer/get" + query, undefined, true)));
			await request("/answer/post" + query, await localDescription());
		} else {
			await request("/offer/post" + query, await localDescription());
			await pc.setRemoteDescription(JSON.parse(await request("/answer/get" + query, undefined, true)));
		}
		while (channels.control?.dc.readyState !== "open" || channels.rollback?.dc.readyState !== "open") {
			abort.signal.throwIfAborted();
			if (pc.connectionState === "failed") throw Error("WebRTC connection failed");
			await pause();
		}
		clearTimeout(timeout);
		removeLobby();
		if (!tabs) {
			panel.remove();
			restart.textContent = "Return to lobby";
		}
		window.__ikemenPeer = {
			control: channels.control, rollback: channels.rollback, close,
			playing() {
				active = true;
				document.body.append(leave);
				tabs?.playing();
			},
			rewound() { restores++; tabs?.rewound(restores); },
			interrupted() { interrupted = true; },
			result() {
				if (interrupted || !active) return "Match interrupted. Return to the lobby to reconnect.";
				return "Match finished · " + restores + (restores === 1 ? " rollback" : " rollbacks");
			}
		};
		tabs?.connected();
		return ["-windowed", "-width", "640", "-height", "480", "-rounds", "1", "-time", tabs ? "45" : "15",
			"-p1", "kfm", "-p2", "kfm", "-p2.pal", "2", "-draws", "0",
			"-s", "stages/stage0.def", "-log", "save/webrtc.txt",
			"-ip", host ? "" : "webrtc"];
	} catch (err) {
		close();
		throw err;
	}
};

async function localRoom(setStatus) {
	const overlay = document.getElementById("overlay");
	const panel = document.createElement("section");
	panel.style.cssText = "display:grid;gap:12px;max-width:min(360px,90vw);text-align:center";
	panel.innerHTML = `<strong>Local WebRTC · Quick VS</strong>
		<span>Kung Fu Man vs Kung Fu Man · First to one win</span>
		<button type="button" id="host-match">Host match</button>
		<form><input placeholder="Room code" aria-label="Room code" required
			maxlength="32" pattern="[A-Za-z]+" spellcheck="false" autocapitalize="off" autocomplete="off">
			<button type="submit">Join match</button></form>
		<output aria-live="polite"></output>`;
	for (const item of panel.querySelectorAll("button,input")) {
		item.style.cssText = "font:inherit;border-radius:5px;border:0;padding:8px 12px;max-width:46vw";
	}
	overlay.append(panel);
	document.getElementById("progress-track").hidden = true;
	setStatus("Open this page in a second browser on this computer.");
	const room = await new Promise(resolve => {
		panel.querySelector("button").onclick = () => resolve("");
		panel.querySelector("form").onsubmit = event => {
			event.preventDefault();
			resolve(panel.querySelector("input").value.trim());
		};
	});
	for (const item of panel.querySelectorAll("button,form")) item.hidden = true;
	const restart = document.createElement("button");
	restart.textContent = "Back to lobby";
	restart.style.cssText = "font:inherit;padding:8px 14px";
	restart.onclick = () => location.reload();
	overlay.append(restart);

	return { host: room === "", room, restart, panel };
}
// main.js -- boot sequence: mount content.zip into the in-memory fs (lazily
// via its central directory when the host supports Range requests, else in
// full), prefetch the boot-critical prefixes, chdir, then instantiate and
// run ikemen.wasm.
"use strict";

// Retain recent output for the error overlay.
window.__ikemenBootLog = [];

(() => {
	const overlay = document.getElementById("overlay");
	const bar = document.getElementById("progress-bar");
	const status = document.getElementById("status");
	const errorBox = document.getElementById("error");
	const events = new AbortController();
	window.__ikemenEventSignal = events.signal;

	function setStatus(text) { status.textContent = text; }
	function setProgress(frac) { bar.style.width = Math.round(frac * 100) + "%"; }
	function showError(text) {
		if (errorBox.textContent) return;
		overlay.classList.remove("hidden");
		errorBox.style.display = "block";
		errorBox.textContent = text;
		setStatus("Game error");
	}

	window.__ikemenShowError = showError;
	document.getElementById("ikemen-canvas").addEventListener("webglcontextlost", () => {
		showError("The graphics context was lost. Reload this page to play again.");
	}, { signal: events.signal });

	function fmtMB(n) { return (n / (1024 * 1024)).toFixed(1) + " MB"; }

	// Keep the touch controls and file picker inside the fullscreen element.
	window.__ikemenToggleFullscreen = async () => {
		try {
			if (document.fullscreenElement) await document.exitFullscreen();
			else if (document.fullscreenEnabled) await document.documentElement.requestFullscreen();
		} catch (error) {
			console.warn("Fullscreen unavailable", error);
		}
	};

	async function boot() {
		if (!window.__ikemenLoader) throw new Error("Could not load the game picker. Reload this page to try again.");
		const dlProgress = (loaded, total) => {
			if (total > 0) {
				setProgress(loaded / total);
				setStatus("Downloading content… " + fmtMB(loaded) + " / " + fmtMB(total));
			} else {
				setStatus("Downloading content… " + fmtMB(loaded));
			}
		};
		// Lazy mode (default): mount only content.zip's central directory and
		// stream file bodies on demand, so chars/stages/sound download when
		// first played. ?eager=1 forces the old full download (debug/escape
		// hatch); hosts without HTTP Range support fall back to it anyway.
		let mode = "eager";
		if (new URLSearchParams(location.search).get("eager") === "1") {
			setStatus("Downloading content…");
			await mountZip("content.zip", "/ikemen", dlProgress);
			console.log("fs: eager mode forced (?eager=1)");
		} else {
			setStatus("Fetching content index…");
			const res = await mountZipIndex("content.zip", "/ikemen", { onProgress: dlProgress });
			if (res.lazy) {
				mode = "lazy";
				console.log("fs: lazy index mounted, " + res.files + " files");
				// Boot-critical prefixes, prefetched in parallel so boot is
				// not a waterfall of tiny Range requests: data/ and font/
				// (motif, lifebar, fonts), external/ (the engine runs
				// external/script/*.lua at startup) and video/ (boot
				// storyboards, when the content ships them). chars/,
				// stages/ and sound/ stay lazy.
				setStatus("Downloading core data…");
				await prefetchLazy("/ikemen", ["data/", "font/", "external/", "video/"], (done, total) => {
					if (total > 0) {
						setProgress(done / total);
						setStatus("Downloading core data… " + fmtMB(done) + " / " + fmtMB(total));
					}
				});
				const st = globalThis.__fsLazyStats;
				console.log("fs: boot prefetch done, " + st.hydrated + "/" + st.files + " files hydrated (" + fmtMB(st.hydratedBytes) + " of " + fmtMB(st.bytes) + ")");
			} else {
				console.log("fs: host lacks Range support, downloaded full bundle");
			}
		}
		setProgress(1);

		// Saved progress takes precedence over the archive's initial save files.
		if (!window.__ikemenTabs) {
			const game = await window.__ikemenLoader.applyStoredOverlay(setStatus, setProgress);
			restoreSaves(game);
		}
		globalThis.process.chdir("/ikemen");

		setStatus("Loading engine… (" + (mode === "lazy" ? "streaming content on demand" : "full bundle downloaded") + ")");
		const go = new Go();
		go.argv = ["ikemen"];
		let result;
		try {
			result = await WebAssembly.instantiateStreaming(fetch("ikemen.wasm"), go.importObject);
		} catch (e) {
			// Fallback for servers without application/wasm MIME.
			const resp = await fetch("ikemen.wasm");
			if (!resp.ok) throw new Error("ikemen.wasm: HTTP " + resp.status);
			result = await WebAssembly.instantiate(await resp.arrayBuffer(), go.importObject);
		}

		if (window.__ikemenLobby) go.argv.push(...await window.__ikemenLobby(setStatus));
		overlay.classList.add("hidden");
		if (!window.__ikemenTabs) showControlsHint();
		let exitCode = 0;
		go.exit = (code) => { exitCode = code; };
		try {
			await go.run(result.instance);
		} finally {
			window.__ikemenPeer?.close();
			// Lua can exit directly, bypassing the engine's normal shutdown.
			events.abort();
			delete window.__ikemenEventSignal;
			delete window.__ikemenShowError;
			closeAudio(window.__ikemenAudioContext);
			delete window.__ikemenResumeAudio;
			delete window.__ikemenCloseAudio;
			delete window.__ikemenPlayVideo;
			delete window.__ikemenRumble;
			// Go 1.27's wasm_exec.js can leave a pending timer after os.Exit.
			const timers = go._scheduledTimeouts;
			if (timers instanceof Map) {
				for (const timer of timers.values()) clearTimeout(timer);
				timers.clear();
			}
		}
		const msg = "Engine exited with code " + exitCode;
		window.__ikemenBootLog.push(msg);
		if (exitCode !== 0) showError(msg + "\n\nLast output:\n" + window.__ikemenBootLog.slice(-20).join("\n"));
		else {
			overlay.classList.remove("hidden");
			setStatus(window.__ikemenPeer?.result() || "Game closed. Reload this page to play again.");
			if (window.__ikemenTabs) await window.__ikemenTabs.summary();
		}
	}

	// Browser promises can settle after the corresponding Go callback has been released.
	function resumeAudio() {
		if (window.__ikemenTabs && document.hidden) return;
		const audio = window.__ikemenAudioContext;
		if (audio && (audio.state === "suspended" || audio.state === "interrupted")) {
			audio.resume().catch(() => {});
		}
	}
	function closeAudio(audio) {
		if (audio === window.__ikemenAudioContext) delete window.__ikemenAudioContext;
		if (audio && audio.state !== "closed") audio.close().catch(() => {});
	}
	window.__ikemenResumeAudio = resumeAudio;
	window.__ikemenCloseAudio = closeAudio;
	window.__ikemenPlayVideo = async (video, blocked) => {
		try {
			await video.play();
		} catch (e) {
			if (e.name === "NotAllowedError" && !events.signal.aborted && video.hasAttribute("src")) blocked();
		}
	};
	window.__ikemenRumble = async (actuator, effect) => {
		try {
			if (effect) await actuator.playEffect?.("dual-rumble", effect);
			else await actuator.reset?.();
		} catch { /* Vibration is optional. */ }
	};
	window.addEventListener("pointerdown", resumeAudio, { signal: events.signal });
	window.addEventListener("keydown", resumeAudio, { signal: events.signal });

	// Build stamp (written by build/wasm/build_web.sh at package time): shown in the
	// footer; loader.js "Check for updates" compares it against a fresh fetch.
	fetch("version.txt").then((r) => (r.ok ? r.text() : null)).then((t) => {
		if (!t) return;
		window.__ikemenBuild = t.trim();
		const credit = document.getElementById("credit");
		if (credit) credit.append(" · build " + window.__ikemenBuild);
	}).catch(() => { /* stamp is optional (absent on bare static hosts) */ });

	boot().catch((err) => {
		window.__ikemenPeer?.close();
		window.__ikemenTabs?.failed();
		const detail = window.__ikemenTabs ? String(err) : err?.stack || String(err);
		window.__ikemenBootLog.push("BOOT-ERROR: " + detail);
		console.error(err);
		showError(detail + "\n\nLast output:\n" + window.__ikemenBootLog.slice(-20).join("\n"));
	});
})();

// Transient controls hint shown once the engine takes over; any keypress or
// 10 seconds dismisses it. Suppressed on touch devices (they get the overlay
// gamepad instead).
function showControlsHint() {
	if (window.matchMedia && window.matchMedia("(pointer: coarse)").matches) return;
	const el = document.createElement("div");
	el.textContent = "Arrows to move · Z to confirm · Enter to start · Esc to go back · Shift+F8 to load a game";
	el.style.cssText = "position:fixed;left:50%;bottom:2.2rem;transform:translateX(-50%);" +
		"background:rgba(10,10,14,.85);color:#ddd;padding:.55em 1.1em;border-radius:2em;" +
		"font:14px/1.4 system-ui,sans-serif;z-index:40;pointer-events:none;transition:opacity .6s;width:max-content;max-width:85vw;text-align:center";
	document.body.appendChild(el);
	const bye = () => {
		el.style.opacity = "0";
		setTimeout(() => el.remove(), 700);
		window.removeEventListener("keydown", bye);
	};
	window.addEventListener("keydown", bye);
	window.addEventListener("touchstart", bye, { once: true, passive: true });
	setTimeout(bye, 10000);
}
