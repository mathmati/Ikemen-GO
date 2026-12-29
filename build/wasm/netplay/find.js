// Automatic pairing for the private lobby. Use the same stock game and
// isolated in-memory saves as the two-tab demo, with independent controls.
"use strict";
window.__ikemenTabs = (() => {
	const $ = id => document.getElementById(id);
	const hud = document.querySelector(".hud");
	const keepAwake = async () => {
		if (document.hidden) return;
		try { await navigator.wakeLock?.request("screen"); } catch {}
	};
	document.addEventListener("visibilitychange", keepAwake);
	document.addEventListener("pointerdown", keepAwake, {once:true});
	let cpu = false, left = false;
	let side = "P1";
	let channel;
	function controls(...ids) {
		for (const id of ["find", "cpu", "cancel", "home", "wait", "rematch"]) $(id).hidden = !ids.includes(id);
	}
	function lobby() {
		window.roomUI.finishLoading();
		window.roomUI.lock(false);
		controls("find", "cpu");
		$("cpu").textContent = "Play CPU";
		$("p2").textContent = "Open";
		$("status").textContent = "Ready to play";
		$("progress-track").hidden = true;
	}
	async function ready(content) {
		const response = await fetch("version.txt", {cache:"no-store"});
		if (!response.ok) throw Error("Couldn’t confirm the game version. Reload to try again.");
		const build = (await response.text()).trim();
		const key = encodeURIComponent(build + "/" + content);
		const choice = await window.__arcade.choose(key, controls, lobby);
		controls();
		window.roomUI.match(choice);
		$("progress-track").hidden = true;
		cpu = !!choice.cpu;
		side = cpu || choice.host ? "P1" : "P2";
		document.body.dataset.role = side;
		$("p1").textContent = side === "P1" ? "You" : "Player";
		$("p2").textContent = cpu ? "CPU · 1" : side === "P2" ? "You" : "Player";
		$("side").textContent = side + (cpu ? " vs CPU" : " vs player");
		document.title = $("side").textContent + " · Quick match";
		$("stats").textContent = cpu ? "Beginner" : "0 rollbacks";
		$("status").textContent = cpu ? "Starting CPU match…" : "Opponent found";
		if (cpu) {
			window.addEventListener("keydown", event => {
				if (event.code === "Escape") left = true;
			}, {capture:true, signal:window.__ikemenEventSignal});
			const leave = document.createElement("button");
			leave.id = "leave";
			leave.textContent = "Leave match";
			leave.style.cssText = "position:fixed;top:8px;right:8px;z-index:50";
			leave.onclick = () => {
				const signal = window.__ikemenEventSignal;
				if (!signal || signal.aborted) return;
				const esc = {key:"Escape", code:"Escape"};
				window.dispatchEvent(new KeyboardEvent("keydown", esc));
				// Escape can exit Go synchronously. Let its listeners detach first.
				setTimeout(() => {
					if (!signal.aborted) window.dispatchEvent(new KeyboardEvent("keyup", esc));
				}, 0);
			};
			document.body.append(leave);
		}
		return choice;
	}
	function chat(dc) {
		if (channel) return dc.close();
		channel = dc;
		const lines = $("lines");
		let muted = false, lastIn = -Infinity, lastOut = -Infinity;
		function panel(open) {
			$("messages").hidden = !open;
			$("chat").setAttribute("aria-expanded", String(open));
			$("chat").textContent = "Chat";
			// Release any held game inputs before the message field takes focus.
			if (open) window.dispatchEvent(new Event("blur"));
			else document.activeElement?.blur();
		}
		$("chat").onclick = () => panel($("messages").hidden);
		$("close").onclick = () => panel(false);
		$("mute").onclick = () => {
			muted = !muted;
			$("mute").textContent = muted ? "Unmute" : "Mute";
			$("mute").setAttribute("aria-pressed", String(muted));
			$("notice").textContent = muted ? "Incoming messages muted." : "Chat on.";
			if (muted) lines.replaceChildren();
		};
		for (const type of ["keydown","keyup","paste"]) {
			$("messages").addEventListener(type, event => {
				event.stopPropagation();
				if (type === "keydown" && event.key === "Escape") {
					event.preventDefault();
					panel(false);
				}
			});
		}
		function append(who, value) {
			const line = document.createElement("li");
			const label = document.createElement("b");
			label.textContent = who + "  ";
			if (who === "You") line.className = "own";
			line.append(label, document.createTextNode(value));
			lines.append(line);
			if (lines.children.length > 24) lines.firstElementChild.remove();
			lines.scrollTop = lines.scrollHeight;
		}
		function message(s) {
			return typeof s === "string" && s.length <= 120 ?
				s.replace(/[\u0000-\u001f\u007f-\u009f\u202a-\u202e\u2066-\u2069]/g, "").trim() : "";
		}
		dc.onmessage = ({data}) => {
			if (muted || performance.now() - lastIn < 400) return;
			const text = message(data);
			if (!text) return;
			lastIn = performance.now();
			append("Opponent", text);
			if ($("messages").hidden) $("chat").textContent = "Chat •";
		};
		function send(value) {
			const text = message(value);
			if (!text || dc.readyState !== "open") return;
			if (performance.now() - lastOut < 600 || dc.bufferedAmount > 4096) {
				$("notice").textContent = "Wait a moment before sending again.";
				return;
			}
			dc.send(text);
			lastOut = performance.now();
			append("You", text);
			$("notice").textContent = muted ? "Incoming messages muted." : "Sent";
			return true;
		}
		for (const btn of document.querySelectorAll(".phrases button")) btn.onclick = () => send(btn.textContent);
		$("compose").onsubmit = event => {
			event.preventDefault();
			if (send($("text").value)) $("text").value = "";
		};
		dc.onopen = () => { if (!hud.hidden) $("chat").hidden = false; };
		dc.onclose = () => {
			panel(false);
			$("chat").hidden = true;
			lines.replaceChildren();
			$("text").value = "";
		};
	}
	// Leave the game surface alone. Only the CSS size changes on rotation,
	// browser zoom or switching screens.
	const expand = $("expand");
	const screen = matchMedia("(display-mode: fullscreen)");
	let idle;
	function showTools() {
		if (!document.body.classList.contains("playing")) return;
		document.body.classList.remove("quiet");
		clearTimeout(idle);
		if (document.body.classList.contains("immersive")) {
			idle = setTimeout(() => document.body.classList.add("quiet"), 1700);
		}
	}
	function display() {
		const active = !!document.fullscreenElement;
		expand.hidden = !document.fullscreenEnabled && !active;
		expand.title = active ? "Exit fullscreen" : "Fullscreen";
		expand.setAttribute("aria-label", expand.title);
		expand.setAttribute("aria-pressed", String(active));
		document.body.classList.toggle("immersive", active || screen.matches);
		showTools();
	}
	expand.onclick = async () => {
		await window.__ikemenToggleFullscreen();
		expand.blur();
		display();
	};
	document.addEventListener("fullscreenchange", display);
	screen.addEventListener("change", display);
	window.addEventListener("resize", display);
	window.addEventListener("pointermove", e => {
		if (e.pointerType === "mouse") showTools();
	});
	window.addEventListener("pointerdown", e => {
		if (!e.target.closest(".itc-pad")) showTools();
	});
	window.addEventListener("keydown", e => {
		if (e.key === "Tab") showTools();
	});
	function playing() {
		window.roomUI.finishLoading();
		hud.hidden = false;
		document.body.classList.add("playing");
		const leave = $("leave");
		if (leave) {
			leave.removeAttribute("style");
			leave.textContent = "Leave";
			leave.setAttribute("aria-label", "Leave match");
			$("match-tools").append(leave);
		}
		display();
		window.dispatchEvent(new Event("room-playing"));
		$("chat").hidden = channel?.readyState !== "open";
	}
	function stop() {
		window.roomUI.finishLoading();
		window.dispatchEvent(new Event("room-end"));
		channel?.close();
		hud.hidden = $("messages").hidden = $("chat").hidden = true;
		clearTimeout(idle);
		document.body.classList.remove("playing", "quiet");
		$("leave")?.remove();
		$("progress-track").hidden = true;
		controls("home");
	}
	async function summary() {
		if (window.__arcade.end()) return;
		stop();
		const log = await window.__ikemenLoader.readMatchReport().catch(() => "");
		const result = log.match(/"WinSide"\] => (-1|0|1)(?!\d)/);
		// StatsMatch can contain a default win side before a round finishes.
		const played = /"LastRound"\] => [1-9]\d*/.test(log);
		const complete = result && played && !left && (cpu || $("status").textContent.startsWith("Match finished"));
		const winner = complete ? Number(result[1]) : -1;
		$("heading").textContent = !complete ? "Match ended" : winner < 0 ? "Draw" :
			side === "P" + (winner + 1) ? "You win" : cpu ? "CPU wins" : "You lose";
		$("tag").textContent = cpu ? "Beginner CPU" : "Player match";
		$("intro").textContent = window.roomUI.state.Tournament ? "Return to the lobby for the next fixture." : "For another round, both players return to the lobby and choose Fight.";
		if (cpu) $("status").textContent = complete ? "CPU match finished" : "CPU match stopped";
		else if (complete) await window.__arcade.score(log,winner);
		else window.__arcade.left();
	}
	function connected() {
		const path=document.body.dataset.transport === "relay" ? "Relay" : "Direct";
		$("status").textContent=path+" · Synchronising match…";
	}
	return {ready, chat, connected, playing, summary, failed() { window.__arcade.left();window.__arcade.end();stop(); },
		rewound(n) { $("stats").textContent = n + (n === 1 ? " rollback" : " rollbacks"); }};
})();
