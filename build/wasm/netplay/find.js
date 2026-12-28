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
	let search, channel;
	function controls(...ids) {
		for (const id of ["find", "cpu", "cancel", "home"]) $(id).hidden = !ids.includes(id);
	}
	function lobby() {
		controls("find", "cpu");
		$("p2").textContent = "Open";
		$("status").textContent = "Ready to play";
		$("progress-track").hidden = true;
	}
	async function ready(content) {
		const response = await fetch("version.txt", {cache:"no-store"});
		if (!response.ok) throw Error("Couldn’t confirm the game version. Reload to try again.");
		const build = (await response.text()).trim();
		const key = encodeURIComponent(build + "/" + content);
		lobby();
		const choice = await new Promise(resolve => {
			$("cpu").onclick = () => {
				search?.abort();
				resolve({cpu: true});
			};
			$("cancel").onclick = () => {
				search?.abort();
				lobby();
			};
			window.addEventListener("pagehide", () => search?.abort(), {once:true});
			$("find").onclick = async () => {
				controls("cancel", "cpu");
				$("p2").textContent = "Searching";
				$("progress-track").hidden = false;
				const controller = new AbortController();
				search = controller;
				const start = performance.now();
				function count() {
					const left = Math.max(0, 45000 - performance.now() + start);
					$("progress-bar").style.width = (left / 450) + "%";
					$("status").textContent = "Looking for a player… CPU in " + Math.ceil(left / 1000) + "s";
				}
				count();
				const clock = setInterval(count, 250);
				const timeout = setTimeout(() => controller.abort("timeout"), 56000);
				try {
					const response = await fetch("/find?game=" + key, {method:"POST", signal:controller.signal});
					if (!response.ok) throw Error();
					const ticket = await response.json();
					if (!ticket.cpu && !ticket.room) throw Error();
					if (!controller.signal.aborted) resolve(ticket);
				} catch {
					if (!controller.signal.aborted || controller.signal.reason === "timeout") {
						lobby();
						$("status").textContent = "Search unavailable. Try again or play the CPU.";
					}
				} finally {
					clearInterval(clock);
					clearTimeout(timeout);
				}
			};
		});
		controls();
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
	function playing() {
		hud.hidden = false;
		document.body.classList.add("playing");
		$("chat").hidden = channel?.readyState !== "open";
	}
	function stop() {
		channel?.close();
		hud.hidden = $("messages").hidden = $("chat").hidden = true;
		document.body.classList.remove("playing");
		$("leave")?.remove();
		$("progress-track").hidden = true;
		controls("home");
	}
	async function summary() {
		stop();
		const log = await window.__ikemenLoader.readMatchReport().catch(() => "");
		const result = log.match(/"WinSide"\] => (-?\d+)/);
		const complete = result && !left && (cpu || $("status").textContent.startsWith("Match finished"));
		const winner = complete ? Number(result[1]) : -1;
		$("heading").textContent = !complete ? "Match ended" : winner < 0 ? "Draw" :
			side === "P" + (winner + 1) ? "You win" : cpu ? "CPU wins" : "You lose";
		$("tag").textContent = cpu ? "Beginner CPU" : "Player match";
		$("intro").textContent = "For another round, both players return to the lobby and choose Find opponent.";
		if (cpu) $("status").textContent = complete ? "CPU match finished" : "CPU match stopped";
	}
	return {ready, chat, playing, summary, failed:stop, connected() {},
		rewound(n) { $("stats").textContent = n + (n === 1 ? " rollback" : " rollbacks"); }};
})();
