"use strict";

(() => {
	const $ = id => document.getElementById(id);
	const room = window.roomUI;
	let sending = false;
	async function send(action, target) {
		if (sending) return;
		const cup = room.state.Tournament;
		const turn = cup?.Turn;
		sending = true;
		try {
			if ((action==="register" || action==="ready" && !cup?.Ready[room.state.Me]) && !await room.save()) return;
			await room.send({Action:action, Turn:turn, Mode:$("mode").value, Target:target});
			room.note("");
		} catch (e) { room.note(e.message); }
		finally { sending=false; }
	}
	for (const id of ["create","register","drop","start","ready","retry"]) $(id).onclick=()=>send(id);
	$("close-cup").onclick=()=>{
		if (room.state.Tournament?.Phase==="done" || confirm("Close this tournament and clear its schedule?")) send("close");
	};
	$("interrupt").onclick=()=>{
		if(confirm("Discard this game? Ask both players to leave the match before restarting.")) send("interrupt");
	};
	function button(text, action) {
		const btn=document.createElement("button");
		btn.textContent=text;
		btn.onclick=action;
		return btn;
	}
	const pair = g => room.name(g.P1)+" vs "+room.name(g.P2);
	const line = text => {
		const li=document.createElement("li");
		li.textContent=text;
		return li;
	};
	let last="";
	window.addEventListener("room-state",({detail:s})=>{
		if(room.playing) return;
		const t=s.Tournament;
		const turn=t?.Turn;
		document.body.classList.toggle("tournament",!!t);
		$("tag").textContent=t?"Private room  /  Tournament":"Private room  /  Quick match";
		$("new-cup").hidden=!s.Host || !!t;
		$("cup").hidden=!t;
		$("host-settings").hidden=!s.Host || (!!t && t.Phase!=="signup");
		$("share").disabled=$("fighter").disabled=$("nickname").disabled=room.busy || !!t?.Ready?.[s.Me];
		if(!t){last="";return}
		const snapshot=JSON.stringify([t,s.Host,s.Players.map(p=>[p.Name,p.Online])]);
		if(snapshot===last)return;
		last=snapshot;
		const entries=t.Entries || [], games=t.Games || [], g=games[0];
		const entered=entries.includes(s.Me),signup=t.Phase==="signup",done=t.Phase==="done";
		const yours=g && (s.Me===g.P1 || s.Me===g.P2);
		$("cup-name").textContent=(t.Mode==="league"?"Round robin":"Single elimination")+"  /  "+entries.length+" players";
		$("cup-title").textContent=signup?"Registration open":done?room.name(t.Champion)+" wins!":pair(g);
		$("cup-note").textContent=t.Notice || (signup?
			"Enter to compete, or stay in the room to watch. 2–8 players.":
			done?"Tournament complete":g.Stage+" · Round "+g.Round+" · "+(t.Phase==="playing"?"Match in progress":
			(yours?"Choose your fighter and ready up.":"Waiting for both fighters.")));
		$("register").hidden=!signup||entered||entries.length>=8;
		$("drop").hidden=!signup||!entered;
		$("start").hidden=!signup||!s.Host;
		$("start").disabled=entries.length<2;
		$("ready").hidden=!yours||t.Phase!=="ready";
		$("ready").textContent=t.Ready?.[s.Me]?"Cancel ready":"Ready to fight";
		$("manage").hidden=!s.Host;
		$("retry").hidden=t.Phase!=="hold";
		$("interrupt").hidden=t.Phase!=="playing";
		$("close-cup").hidden=t.Phase==="playing";
		$("walkover").replaceChildren();
		if (s.Host && g && t.Phase!=="playing") {
			for(const id of [g.P1,g.P2]){
				$("walkover").append(button("Award win to "+room.name(id),()=>{
					if (room.state.Tournament?.Turn===turn && confirm("Award this game to "+room.name(id)+" by walkover?")) send("award",id);
				}));
			}
		}
		const list=entries.slice();
		if(t.Mode==="league") list.sort((a,b)=>(t.Points[b]||0)-(t.Points[a]||0));
		$("seeds").replaceChildren(...list.map(id=>{
			const online=s.Players.find(p=>p.ID===id)?.Online;
			const item=line(room.name(id)+(!online?" · Away":t.Ready?.[id]?" · Ready":"")+
				(t.Mode==="league"&&!signup?" · "+(t.Points[id]||0)+" pts":""));
			if(g && [g.P1,g.P2].includes(id)) item.className="scheduled";
			if(signup&&s.Host&&id!==s.Me) item.append(button("Remove",()=>send("remove",id)));
			return item;
		}));
		$("fixture-list").hidden=signup;
		$("fixtures").replaceChildren(...games.map(m=>line(m.Stage+" "+m.Round+" · "+pair(m))),
			...(t.Results||[]).slice().reverse().map(m=>line(pair(m)+" · "+
				(m.Winner?room.name(m.Winner)+" won":"Draw")+(m.Walkover?" by walkover":""))));
	});
})();
