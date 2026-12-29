"use strict";

window.roomUI = (() => {
	const $ = id => document.getElementById(id);
	const note = text => $("room-note").textContent = text;
	const player = id => state?.Players.find(p => p.ID === id);
	const name = id => player(id)?.Name || "Fighter " + id;
	let state, catalog, game, sequence = 0, applied = 0, playing = false, busy = false;
	let pending = Promise.resolve();
	const option = (items,id) => items.find(item => item.ID === id)?.Name || id;

	function fill(select, items) {
		for (const item of items) {
			const duplicate = items.some(other => other !== item && other.Name === item.Name);
			select.add(new Option(item.Name + (duplicate ? " · " + item.ID : ""), item.ID));
		}
	}

	function show(snapshot) {
		state = snapshot;
		const people = state.Players.filter(p => p.Online);
		$("count").textContent = people.length + " in the room";
		$("people").replaceChildren(...people.map(p => {
			const li = document.createElement("li");
			const title = document.createElement("b");
			title.textContent = p.Name + (p.ID === state.Me ? " · You" : "") + (p.Organizer ? " ★" : "");
			const sub = document.createElement("small");
			sub.textContent = option(catalog.Fighters,p.Fighter) + (p.Playing ? " · Fighting" : "");
			li.append(title, sub);
			return li;
		}));
		const rules = state.Rules;
		$("fine").textContent = option(catalog.Stages,rules.Stage) + " · " + rules.Seconds + "s · First to " + rules.Wins + " · Level 1 CPU";
		$("host-settings").hidden = !state.Host || playing;
		window.dispatchEvent(new CustomEvent("room-state",{detail:state}));
	}

	async function request(action) {
		const seq = ++sequence;
		const init = {cache:"no-store",signal:AbortSignal.timeout(9000)};
		if (action) Object.assign(init,{method:"POST",body:JSON.stringify(action)});
		const response = await fetch("/room",init);
		if (response.status===410) {
			sessionStorage.removeItem("quick-invite");
			location.replace("/?removed");
		}
		if (!response.ok) throw Error(response.status===409 ? (await response.text()).trim() : "Room unavailable. Check your invitation.");
		const snapshot = await response.json();
		if (seq>applied) {
			applied=seq;
			show(snapshot);
		}
		return snapshot;
	}

	function send(action) {
		const task = pending.then(() => request(action));
		pending = task.catch(() => {});
		return task;
	}

	async function save() {
		try {
			await send({Share:$("share").checked,Action:"profile",Game:game,Name:$("nickname").value.trim(),Fighter:$("fighter").value});
			note("");
			return true;
		} catch(err) {note(err.message);return false}
	}

	function lock(value) {
		busy=value;
		for(const id of ["nickname","fighter","share","set-rules"]) $(id).disabled=value;
	}

	// Remain visible across the handoff from the launcher to Go. GGPO's
	// running event, not the first successful connection, clears the card.
	let progress, clock;
	function finishLoading() {
		progress?.disconnect();
		progress=null;
		clearInterval(clock);
		$("match-load").hidden=true;
		$("overlay").inert=false;
	}
	function beginLoading(picks) {
		const start=performance.now();
		const update=()=>{
			if($("error").textContent) return finishLoading();
			const phase=$("status").textContent;
			if($("load-phase").textContent!==phase) $("load-phase").textContent=phase;
			const seconds=Math.floor((performance.now()-start)/1000);
			$("load-time").textContent=seconds+"s";
			if(seconds>=12) $("load-hint").textContent="Still waiting. Check that both games are on screen, or return to the lobby to try again.";
		};
		$("load-one").textContent=option(catalog.Fighters,picks.P1);
		$("load-two").textContent=option(catalog.Fighters,picks.P2);
		$("load-stage").textContent=option(catalog.Stages,picks.Stage)+" · First to "+picks.Wins;
		$("load-hint").textContent="Keep the game visible on both devices.";
		$("match-load").hidden=false;
		$("overlay").inert=true;
		$("match-load").focus({preventScroll:true});
		progress=new MutationObserver(update);
		for(const node of [$("status"),$("error")]) progress.observe(node,{childList:true,subtree:true,characterData:true});
		clock=setInterval(update,1000);
		update();
	}

	async function prepare(picks) {
		const stage=catalog.StageFiles[picks.Stage];
		const ids=[picks.P1,picks.P2];
		if (!stage || !ids.every(id=>catalog.Fighters.some(f=>f.ID===id))) throw Error("Unknown match content");
		$("status").textContent="Loading fighters and stage…";
		beginLoading(picks);
		await prefetchLazy("/ikemen", [...ids.map(id=>"chars/"+id+"/"), ...stage], (done,total)=>{
			if(total) $("status").textContent="Loading fighters and stage… "+Math.floor(100*done/total)+"%";
		});
	}

	function practice() {
		return {...state.Rules,P1:$("fighter").value,P2:$("sparring").value};
	}

	async function open(key) {
		game=key;
		const res=await fetch("/catalog",{cache:"no-store"});
		if(!res.ok) throw Error("Unable to load the room roster.");
		catalog=await res.json();
		fill($("fighter"),catalog.Fighters);
		fill($("sparring"),catalog.Fighters);
		fill($("arena"),catalog.Stages);
		await request();
		const me=player(state.Me);
		$("share").checked=state.Share;
		$("share").onchange=save;
		$("nickname").value=me.Name;
		$("fighter").value=me.Fighter;
		$("arena").value=state.Rules.Stage;
		$("wins").value=state.Rules.Wins;
		$("duration").value=state.Rules.Seconds;
		$("room-controls").hidden=$("room-people").hidden=false;
		$("nickname").onchange=$("fighter").onchange=save;
		$("set-rules").onclick=async()=>{
			try {
				await send({Action:"rules",Rules:{Stage:$("arena").value,Seconds:+$("duration").value,Wins:+$("wins").value}});
				note("Match rules updated.");
				$("host-settings").open=false;
			} catch(err){note(err.message)}
		};
		async function poll(){
			// A player may keep fighting while a different tab is visible.
			try { if(!document.hidden || document.body.classList.contains("playing")) await request(); }
			catch {if(!playing)note("Reconnecting to the room…")}
			setTimeout(poll,playing ? 3300 : 1400);
		}
		setTimeout(poll,1200);
	}

	function match(choice) {
		playing=true;
		lock(true);
		$("room-controls").hidden=$("room-people").hidden=true;
		const picks=choice.lineup || practice();
		$("char1").textContent=option(catalog.Fighters,picks.P1);
		$("char2").textContent=option(catalog.Fighters,picks.P2);
		document.querySelector(".players").hidden=false;
		window.dispatchEvent(new CustomEvent("room-match",{detail:choice}));
	}
	return {open,match,save,send,prepare,finishLoading,name,lock,practice,note,get state(){return state},get busy(){return busy},get playing(){return playing}};
})();
