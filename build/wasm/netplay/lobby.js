// This launcher is included only in the local WebRTC Quick VS build.
"use strict";

window.__ikemenLobby = async function (setStatus) {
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

	const host = room === "";
	const pc = new RTCPeerConnection({iceServers: []});
	const abort = new AbortController();
	const channels = {};
	let id = room;
	let deleted = false;
	let stopped = false;
	let active = false;
	let interrupted = false;
	let restores = 0;
	const leave = document.createElement("button");
	leave.textContent = "Leave match";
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
		if (host) {
			id = await request("/lobby/host", "");
			panel.querySelector("output").textContent = id;
			setStatus("Enter this room code in the other browser.");
			pc.ondatachannel = event => register(event.channel);
			while (!player) {
				const ids = JSON.parse(await request("/lobby/unregisteredPlayers?id=" + encodeURIComponent(id)));
				player = ids[0];
				if (!player) await pause();
			}
		} else {
			player = JSON.parse(await request("/lobby/join?id=" + encodeURIComponent(id)));
			register(pc.createDataChannel("ikemen-control"));
			register(pc.createDataChannel("ggpo", {ordered: false, maxRetransmits: 0}));
		}
		setStatus("Connecting players…");
		const query = "?lobby_id=" + encodeURIComponent(id) + "&player_id=" + player;
		if (host) {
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
		panel.remove();
		restart.textContent = "Return to lobby";
		window.__ikemenPeer = {
			control: channels.control, rollback: channels.rollback, close,
			playing() {
				active = true;
				document.body.append(leave);
			},
			rewound() { restores++; },
			interrupted() { interrupted = true; },
			result() {
				if (interrupted || !active) return "Match interrupted. Return to the lobby to reconnect.";
				return "Match finished · " + restores + (restores === 1 ? " rollback" : " rollbacks");
			}
		};
		return ["-windowed", "-width", "640", "-height", "480", "-rounds", "1", "-time", "15",
			"-p1", "kfm", "-p2", "kfm", "-p2.pal", "2", "-draws", "0",
			"-s", "stages/stage0.def", "-log", "save/webrtc.txt",
			"-ip", host ? "" : "webrtc"];
	} catch (err) {
		close();
		throw err;
	}
};
