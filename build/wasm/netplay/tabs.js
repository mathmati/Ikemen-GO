// Pair two pages in the same browser. GGPO and game setup use the normal
// WebRTC channels. Only tab coordination and shared controls use the local bus.
"use strict";
window.__ikemenTabs = (() => {
	const $ = id => document.getElementById(id);
	const tag = () => Array.from(crypto.getRandomValues(new Uint8Array(16)),
		b => b.toString(16).padStart(2, "0")).join("");
	const invite = /^#(p1|p2)=([a-f0-9]{32})$/.exec(location.hash);
	const host = invite?.[1] !== "p2";
	const side = host ? "P1" : "P2";
	const channel = invite?.[2] || tag();
	const me = tag();
	if (location.hash) history.replaceState(null, "", location.pathname);
	$("reset").href = location.pathname;
	document.body.dataset.role = side;
	$("side").textContent = side;
	document.title = side + " · Quick VS";
	const hud = document.querySelector(".hud");
	const events = new AbortController();
	let bus, peer, running = false, changing = false, done = false, gone = false;
	let incoming, accept, cancel, hasStarted = false, wake;
	const send = (type, value, to = peer) => bus?.postMessage({from: me, to, type, value});
	const codes = ["ArrowUp","ArrowDown","ArrowLeft","ArrowRight","KeyZ","KeyX","KeyC","KeyA","KeyS","KeyD"];
	const second = ["KeyI","KeyK","KeyJ","KeyL","KeyF","KeyG","KeyH","KeyR","KeyT","KeyY"];
	const held = new Set();

	function input(index, down) {
		if (!Number.isInteger(index) || !codes[index] || !running) return;
		const code = codes[index];
		window.dispatchEvent(new KeyboardEvent(down ? "keydown" : "keyup", {
			code, key: code.startsWith("Key") ? code.slice(3).toLowerCase() : code, cancelable: true
		}));
	}

	// Send button positions only. Either tab can own the physical keyboard.
	function route(code, down) {
		const p1 = codes.indexOf(code);
		const index = p1 >= 0 ? p1 : second.indexOf(code);
		if ((p1 >= 0) === host) input(index, down);
		else send("button", [index, down]);
	}
	function key(event) {
		if (!event.isTrusted || !running || event.ctrlKey || event.metaKey || event.altKey) return;
		if (!codes.includes(event.code) && !second.includes(event.code)) return;
		event.preventDefault();
		event.stopImmediatePropagation();
		if (event.repeat) return;
		const down = event.type === "keydown";
		if (down) held.add(event.code);
		else held.delete(event.code);
		route(event.code, down);
	}
	function release() {
		for (const code of held) route(code, false);
		held.clear();
	}
	function pulse() {
		if (!document.hidden) send("frame");
		wake = requestAnimationFrame(pulse);
	}
	function stop() {
		release();
		running = false;
		cancelAnimationFrame(wake);
		events.abort();
		hud.hidden = true;
		document.body.classList.remove("playing");
	}
	function exit() {
		if (!changing) send("left");
		stop();
		bus?.close();
		bus = null;
	}
	window.addEventListener("pagehide", exit, {once:true});
	window.addEventListener("pageshow", e => { if (e.persisted) location.reload(); });

	function reload(id) {
		if (changing || !/^[a-f0-9]{32}$/.test(id)) return;
		changing = true;
		history.replaceState(null, "", location.pathname + "#" + side.toLowerCase() + "=" + id);
		location.reload();
	}
	function showPaired() {
		$("open").hidden = true;
		$("start").hidden = false;
		$("reset").hidden = false;
		$("p1-state").textContent = $("p2-state").textContent = "Ready";
		$("tag").textContent = side + "  /  Paired";
		$("intro").textContent = "Keep both tabs open. Either player can start the match.";
		$("status").textContent = "Keep one tab visible. Use both sets of keys from that tab.";
	}
	async function ready(content) {
		if (!window.BroadcastChannel || !window.RTCPeerConnection) throw Error("Use a desktop browser with WebRTC and BroadcastChannel support.");
		bus = new BroadcastChannel("ikemen-quick-vs:" + location.pathname + ":" + channel);
		const revision = await fetch("version.txt", {cache:"no-store"}).then(r => {
			if (!r.ok) throw Error("Could not verify this build. Reload both tabs.");
			return r.text();
		});
		const game = revision.trim() + "/" + content;
		$("progress-track").hidden = true;
		$(side.toLowerCase() + "-state").textContent = "Ready";
		if (host) {
			$("open").href = location.pathname + "#p2=" + channel;
			$("open").hidden = false;
			$("status").textContent = "Open the second tab here, then start the match from either tab.";
		} else {
			$("tag").textContent = "P2  /  Joining";
			$("status").textContent = "Looking for player 1 in this browser…";
		}
		await new Promise((resolve, reject) => {
			let timer, retry;
			function clear() { clearInterval(retry); clearTimeout(timer); }
			function fail(message) { clear(); reject(new Error(message)); }
			function start() {
				if (!peer || hasStarted || gone) return;
				hasStarted = true;
				clear();
				$("start").hidden = true;
				$("reset").hidden = true;
				resolve();
			}
			$("start").onclick = () => { send("start"); start(); };
			bus.onmessage = ({data}) => {
				const {from, to, type, value} = data || {};
				if (!from || (to && to !== me)) return;
				if (type === "hello" && host) {
					if (peer && peer !== from) return send("busy", null, from);
					if (game !== value) return send("mismatch", null, from);
					peer = from;
					send("paired");
					if (!hasStarted) showPaired();
					return;
				}
				if (!host && !peer) {
					if (type === "busy") return fail("Both seats are taken. Open a new room to try again.");
					if (type === "mismatch") return fail("The game files or versions differ. Refresh both tabs.");
					if (type !== "paired") return;
					peer = from;
					clear();
					showPaired();
					return;
				}
				if (!peer || peer !== from) return;
				switch (type) {
				case "start": start(); break;
				case "sdp":
					if (accept) accept(value);
					else incoming = value;
					break;
				case "frame":
					if (document.hidden && !done) window.dispatchEvent(new Event("ikemen-peer-frame"));
					break;
				case "button":
					if (Array.isArray(value)) input(value[0], value[1] === true);
					break;
				case "left":
					gone = true;
					$("again").hidden = true;
					$("reset").hidden = false;
					if (!hasStarted) fail("The other tab closed. Open a new room to play.");
					else if (!done) {
						cancel?.(Error("The other tab closed. Start a new room."));
						window.__ikemenPeer?.control.dc.close();
					}
					break;
				case "finished":
					if (done && !gone) $("again").hidden = false;
					$("again").dataset.ready = "yes";
					break;
				case "request-rematch": if (host && done && !gone) $("again").click(); break;
				case "again": if (!host && done && !gone) reload(value); break;
				}
			};
			if (!host) {
				send("hello", game);
				retry = setInterval(() => send("hello", game), 750);
				timer = setTimeout(() => fail("Player 1 was not found. Start from a new room in this browser."), 30000);
			}
		});
		return {host};
	}

	async function exchange(pc, localDescription, signal) {
		const receive = () => new Promise((resolve, reject) => {
			if (incoming) return resolve(incoming);
			if (signal.aborted || gone) return reject(Error("The other tab left. Start a new room."));
			accept = resolve;
			cancel = reject;
			signal.addEventListener("abort", () => reject(Error("Connection timed out. Start a new room.")), {once:true});
		});
		if (!host) send("sdp", await localDescription());
		await pc.setRemoteDescription(JSON.parse(await receive()));
		cancel = null;
		if (host) send("sdp", await localDescription());
	}
	function connected() {
		pulse();
		for (const event of ["keydown","keyup"]) window.addEventListener(event, key, {capture:true, signal:events.signal});
		window.addEventListener("blur", release, {signal:events.signal});
		document.addEventListener("visibilitychange", () => {
			if (document.hidden) {
				release();
				window.__ikemenAudioContext?.suspend().catch(() => {});
			} else window.__ikemenResumeAudio?.();
		}, {signal:events.signal});
	}
	function playing() {
		document.title = side + " · Quick VS";
		hud.hidden = false;
		document.body.classList.add("playing");
		running = true;
	}
	function rewound(count) { $("stats").textContent = count + (count === 1 ? " rollback" : " rollbacks"); }
	function failed() {
		exit();
		$("reset").hidden = false;
		for (const id of ["open","start","again","progress-track"]) $(id).hidden = true;
	}
	async function summary() {
		done = true;
		stop();
		const result = await window.__ikemenLoader.readMatchReport().catch(() => "");
		const win = result.match(/"WinSide"\] => (-?\d+)/);
		const finished = win && $("status").textContent.startsWith("Match finished");
		document.querySelector("h1").textContent = finished ? ["Draw","P1 wins","P2 wins"][+win[1]+1] : "Match ended";
		$("tag").textContent = side + "  /  Quick VS";
		$("intro").textContent = finished ? "One round complete. Keep both tabs open for a rematch." : "The connection ended. Start again from a fresh room.";
		for (const id of ["p1-state","p2-state"]) $(id).textContent = finished ? "Finished" : "Stopped";
		if (!finished) $("status").textContent = gone ? "The other tab closed." : "Match interrupted.";
		$("reset").hidden = false;
		$("again").hidden = gone || !$("again").dataset.ready;
		$("again").onclick = () => {
			if (host) {
				const id = tag();
				send("again", id);
				reload(id);
			} else send("request-rematch");
		};
		send("finished");
	}
	return {ready, exchange, connected, playing, rewound, failed, summary};
})();
