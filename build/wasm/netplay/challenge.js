"use strict";

// A search stays alive while the local engine runs its CPU round. Only a
// fully accepted reservation can start a new, synchronized human match.
window.__arcade = (() => {
	const $ = id => document.getElementById(id);
	const nap = ms => new Promise(resolve => setTimeout(resolve, ms));
	const pending = "ikemen-pending-challenge";
	let current, match, reservation, transfer, cpu = false;
	let waitOnly = false, countdown, gameKey, replay;
	const banner = $("challenger");

	async function duel(ticket, action, result) {
		const r = await fetch("/duel?room=" + encodeURIComponent(ticket.room) + "&action=" + action, {
			method:"POST", body:result ? JSON.stringify(result) : undefined,
			cache:"no-store", signal:AbortSignal.timeout(7000)
		});
		if (!r.ok) throw Error("The challenge expired. Search again.");
		return r.json();
	}

	async function board() {
		try {
			const r = await fetch("/standings", {cache:"no-store"});
			if (!r.ok) throw Error();
			const {Me, Rows} = await r.json();
			let last = -1, rank = 0;
			const lines = Rows.map((p,i) => {
				const tr = document.createElement("tr");
				const points = 3*p.Wins + p.Draws;
				if (points !== last) rank = i+1;
				last = points;
				const you = p.Player === Me;
				if (you) {
					tr.className = "me";
					$("record").textContent = p.Wins + "W  " + p.Losses + "L  " + p.Draws + "D";
				}
				for (const value of [points || p.Losses ? rank : "–", window.roomUI.name(p.Player) + (you ? " · You" : ""), p.Wins, p.Losses, p.Draws, p.Streak, points]) {
					const cell = document.createElement("td");
					cell.textContent = value;
					tr.append(cell);
				}
				return tr;
			});
			$("scores").replaceChildren(...lines);
		} catch {
			$("record").textContent = "Unavailable";
		}
	}
	$("scoreboard").addEventListener("toggle", () => {if ($("scoreboard").open) board()});

	function clearPrompt() {
		clearInterval(countdown);
		banner.hidden = true;
		$("accept").onclick = $("decline").onclick = null;
	}

	function notify(text) {
		$("status").textContent = text;
		if (cpu) $("stats").textContent = text;
	}

	function stop() {
		if (current) current.abort();
		current = null;
		clearPrompt();
		if (reservation && !transfer) duel(reservation,"decline").catch(() => {});
		reservation = null;
		$("standby").hidden = true;
	}
	window.addEventListener("pagehide",()=>{
		if(replay) navigator.sendBeacon("/duel?room="+encodeURIComponent(replay.room)+"&action=withdraw");
		const ticket=match || (!transfer && reservation);
		if (ticket && navigator.sendBeacon("/duel?room="+encodeURIComponent(ticket.room)+"&action=left")) {
			reservation=null;
		}
		stop();
	},{once:true});

	function prompt(ticket) {
		const end = performance.now()+15000;
		banner.hidden = false;
		window.dispatchEvent(new Event("blur"));
		return new Promise(resolve => {
			const finish = yes => {
				clearPrompt();
				resolve(yes);
			};
			$("accept").onclick = () => finish(true);
			$("decline").onclick = () => finish(false);
			const update = () => {
				const left = Math.ceil((end-performance.now())/1000);
				$("seconds").textContent = Math.max(0,left) + "s";
				if (left<=0 || reservation!==ticket) finish(false);
			};
			countdown = setInterval(update,250);
			update();
		});
	}

	async function join(ticket) {
		reservation=ticket;
		$("status").textContent = "Player found. Waiting for both fighters…";
		let prepared=false;
		for (let i=0;i<110;i++) {
			const state = await duel(ticket,prepared?"ready":"accept");
			if (state.State === "play") {
				match = {room:ticket.room, host:state.Host, feed:state.Feed, lineup:state.Lineup};
				reservation = null;
				return match;
			}
			if (state.State === "cancelled") break;
			if (state.State === "loading" && !prepared) {
				try {
					await window.roomUI.prepare(state.Lineup);
					prepared=true;
					$("status").textContent="Ready. Waiting for the other player…";
					continue;
				} catch {
					await duel(ticket,"decline").catch(()=>{});
					window.roomUI.note("Unable to load the selected game files. Check the pack and try again.");
					throw Error("Content unavailable");
				}
			}
			await nap(800);
		}
		throw Error("Challenge ended. You can fight again.");
	}

	async function choose(key, controls, lobby) {
		gameKey=key;
		await window.roomUI.open(decodeURIComponent(key));
		board();
		let saved;
		try {
			saved=JSON.parse(sessionStorage.getItem(pending));
			sessionStorage.removeItem(pending);
		} catch {}
		if (saved && saved.key===key) {
			window.roomUI.lock(true);
			controls();
			try { return await join(saved.ticket); }
			catch { stop(); lobby(); notify("That player left. Search again."); }
		} else lobby();

		return new Promise(resolve => {
			let entering=false;
			async function scheduled(s) {
				if (entering || current || match || cpu || !s.Ticket) return;
				entering=true;
				reservation={room:s.Ticket};
				window.roomUI.lock(true);
				controls();
				try { resolve(await join(reservation)); }
				catch {
					cancel();
					notify("Match interrupted. Check the tournament schedule.");
				} finally { entering=false; }
			}
			window.addEventListener("room-state",e=>scheduled(e.detail));
			scheduled(window.roomUI.state);
			function practise() {
				if (cpu || reservation) return;
				cpu=true;
				$("standby").hidden=!current;
				resolve({cpu:true,lineup:window.roomUI.practice()});
			}
			function cancel() {
				stop();
				window.roomUI.lock(false);
				if (cpu) notify("Practice");
				else lobby();
			}
			$("cancel").onclick = cancel;
			$("standby").onclick = cancel;
			$("cpu").onclick = practise;
			$("wait").onclick = () => {
				waitOnly=true;
				$("wait").hidden=true;
				notify("Hosting. Waiting for another player…");
			};

			async function search() {
				if (current || cpu || !await window.roomUI.save()) return;
				if (current || cpu) return;
				window.roomUI.lock(true);
				current=new AbortController();
				const token=current;
				waitOnly=false;
				controls("cancel","wait","cpu");
				$("cpu").textContent="Practise vs CPU";
				$("p2").textContent="Searching";
				notify("Finding a match…");
				try {
					while (!token.signal.aborted) {
						const start=performance.now();
						const clock=setInterval(() => {
							if (performance.now()-start<1000 || cpu || token.signal.aborted) return;
							$("p2").textContent="Open";
							const left=Math.max(0,45-Math.floor((performance.now()-start)/1000));
							notify(waitOnly ? "Hosting. Waiting for another player…" :
								"Hosting. CPU practice in " + left + "s unless you choose Wait.");
						},400);
						let ticket;
						try {
							const req=await fetch("/find?game="+key,{method:"POST",cache:"no-store",signal:token.signal});
							if (!req.ok) throw Error();
							ticket=await req.json();
						} finally { clearInterval(clock); }
						if (token.signal.aborted) return;
						if (ticket.cpu) {
							if (!waitOnly) practise();
							continue;
						}
						if (!ticket.room) throw Error();
						reservation=ticket;
						controls();
						$("standby").hidden=true;
						if (cpu) {
							if (!await prompt(ticket)) {
								cancel();
								return;
							}
							const state=await duel(ticket,"accept");
							if (state.State==="cancelled" || token.signal.aborted) throw Error();
							sessionStorage.setItem(pending,JSON.stringify({ticket,key}));
							transfer=true;
							notify("Starting fresh match…");
							$("leave")?.click();
							setTimeout(() => { if (transfer) location.replace("/find.html"); },1800);
						} else {
							resolve(await join(ticket));
						}
						return;
					}
				} catch {
					if (token.signal.aborted) return;
					cancel();
					if (!cpu) notify("No match this time. Fight again or practise against the CPU.");
				}
			}
			$("find").onclick=search;
		});
	}

	function end() {
		stop();
		if (transfer) {
			transfer = false;
			location.replace("/find.html");
			return true;
		}
		return false;
	}
	// Keep the same opponents without putting either back in the room
	// queue. Only the host can issue a fresh ticket after both players opt in.
	function offer(ticket) {
		replay=ticket;
		const button=$("rematch");
		button.hidden=false;
		const end=performance.now()+20000;
		let message="Choose Rematch to play the same opponent.";
		const clock=setInterval(update,250);
		function update() {
			const seconds=Math.ceil((end-performance.now())/1000);
			if(seconds<=0) return cancel("Rematch expired.");
			$("intro").textContent=message+" "+seconds+"s";
		}
		update();
		function cancel(text) {
			if(replay!==ticket) return;
			replay=null;
			clearInterval(clock);
			button.hidden=true;
			$("intro").textContent=text+" Return to the lobby to play again.";
			duel(ticket,"withdraw").catch(()=>{});
		}
		button.onclick=async()=>{
			button.textContent="Cancel rematch";
			button.onclick=()=>cancel("Rematch cancelled.");
			message="Waiting for your opponent to choose Rematch…";
			update();
			while(replay===ticket) {
				try {
					const reply=await duel(ticket,"rematch");
					if(replay!==ticket) return;
					if(!reply.Rematch) return cancel("Rematch unavailable.");
					message="Waiting for your opponent to choose Rematch…";
					if(reply.Next) {
						try {
							sessionStorage.setItem(pending,JSON.stringify({ticket:{room:reply.Next},key:gameKey}));
						} catch {return cancel("Unable to save the rematch.")}
						clearInterval(clock);
						replay=null;
						button.hidden=true;
						$("intro").textContent="Starting rematch…";
						location.replace("/find.html");
						return;
					}
				} catch {
					message="Checking the rematch connection…";
				}
				await nap(800);
			}
		};
	}
	async function score(log,winner) {
		if (!match || cpu) return;
		const text = log.replace(/table: 0x[0-9a-f]+/gi,"table");
		const digest=await crypto.subtle.digest("SHA-256",new TextEncoder().encode(text));
		const hash=Array.from(new Uint8Array(digest),b=>b.toString(16).padStart(2,"0")).join("");
		const result={Winner:winner,Digest:hash};
		const until=performance.now()+14000;
		let posted=false;
		$("score-note").textContent="Confirming result…";
		for (let i=0; i<12 && performance.now()<until; i++) {
			try {
				// The host accepts only the first report per seat. Resending the
				// same report is safe if either the request or its reply was lost.
				const {State,Rematch}=posted ? await duel(match,"check") : await duel(match,"result",result);
				posted=true;
				if (State==="counted") {
					const ticket=match;
					match=null;
					if(Rematch) offer(ticket);
					await board();
					$("score-note").textContent="Result confirmed by both players.";
					$("scoreboard").open=true;
					return;
				}
				if (State!=="play") break;
			} catch {
				$("score-note").textContent="Reconnecting to confirm the result…";
			}
			await nap(650);
		}
		$("score-note").textContent="Result unconfirmed. No points shown.";
	}
	function left(){
		if(match)duel(match,"left").catch(()=>{});
	}
	return {choose, end, score, left};
})();
