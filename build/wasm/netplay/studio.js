"use strict";
(() => {
	const $=id=>document.getElementById(id);
	// Names depend only on bracket position. Room nicknames never reach this page.
	const aliases=["—","Ember","Nova","Flint","Tide","Frost","Atlas","Jet","Echo"];
	const pad=n=>String(n).padStart(2,"0");
	let socket, turn, lastFrame=0, lastSample=0, frames=0, previous="";
	const picture=$("video");
	function clear(){
		socket?.close();
		socket=null;
		picture.hidden=true;
		$("slate").hidden=false;
		if(picture.src) URL.revokeObjectURL(picture.src);
		picture.removeAttribute("src");
		$("rate").textContent="Silent video";
	}
	function status(text,ok){
		$("status").textContent=text;
		$("status").dataset.ok=ok ? "yes":"no";
	}
	function connect(){
		const ws=socket=new WebSocket("ws://"+location.host+"/picture?turn="+turn);
		lastSample=lastFrame=performance.now();
		frames=0;
		ws.onmessage=({data})=>{
			if(ws!==socket || !data.size || data.size>131072) return;
			const old=picture.src;
			picture.src=URL.createObjectURL(data.slice(0,data.size,"image/jpeg"));
			if(old) URL.revokeObjectURL(old);
			picture.hidden=false;
			$("slate").hidden=true;
			status("Live view",true);
			lastFrame=performance.now();
			frames++;
			if(lastFrame-lastSample>=2000){
				$("rate").textContent="View "+(frames*1000/(lastFrame-lastSample)).toFixed(1)+" fps";
				frames=0;
				lastSample=lastFrame;
			}
		};
		ws.onclose=()=>{
			if(ws!==socket) return;
			clear();
			status("Waiting",false);
		};
	}
	function draw(s) {
		const done=s.Played||[], queue=s.Upcoming||[], scores=s.Scores||[];
		const next=queue[0], game=next||done.at(-1);
		const stage=game?.Stage;
		const unit=s.Mode==="league"?"pts":"wins";
		function card(id,score,n){
			const seed=document.createElement("em");
			seed.textContent=n ? "Seed "+pad(n)+" / "+unit : "Seed —";
			$(id).replaceChildren(seed,aliases[n]||"—");
			$(score).textContent=n ? scores[n-1] : "–";
		}
		card("left","scoreA",game?.A);
		card("right","scoreB",game?.B);
		$("mode").textContent=s.Mode ? (s.Mode==="league"?"Round robin":"Knockout")+" / "+scores.length+" players" : "Tournament";
		$("round").textContent=s.Champion?"Final result":game?(stage==="Tiebreak"?"Tiebreak ":"Round ")+pad(game.Round):s.Phase==="signup"?"Sign-up":"Stand by";
		$("caption").textContent=s.Champion?"Tournament winner":game?"Match "+pad(done.length+1):"Ikemen GO";
		$("headline").textContent=s.Champion?aliases[s.Champion]:next?aliases[game.A]+" vs "+aliases[game.B]:"Fight room";
		$("hint").textContent=({standby:"Waiting for a tournament",signup:"Registration open",ready:"Waiting for both fighters",
			hold:"Match paused · Awaiting a decision",playing:s.Live?"Connecting to the game":"No shared video yet",done:"Tournament complete"})[s.Phase]||"";
		$("total").textContent=done.length+" played";
		const start=Math.max(0,Math.min(done.length-1,done.length+queue.length-4));
		const items=done.concat(queue).slice(start,start+4).map((g,i)=>{
			const li=document.createElement("li");
			const tag=document.createElement("span");
			if(i+start<done.length) tag.textContent=g.Winner?aliases[g.Winner]+(g.Walkover?" W/O":" won"):"Draw";
			else if(i+start===done.length){
				li.className="current";
				tag.textContent=s.Phase==="playing"?"Now":s.Phase==="hold"?"Hold":"Next";
			} else tag.textContent="R"+pad(g.Round);
			li.append(aliases[g.A]+" vs "+aliases[g.B],tag);
			return li;
		});
		$("draw").replaceChildren(...items);
	}
	async function poll(){
		try {
			const response=await fetch("/status",{credentials:"omit",cache:"no-store",signal:AbortSignal.timeout(2300)});
			if(!response.ok) throw Error();
			const raw=await response.text(), s=JSON.parse(raw);
			if(raw!==previous) draw(s);
			previous=raw;
			if(turn!==s.Turn || !s.Live || performance.now()-lastFrame>3200) clear();
			turn=s.Turn;
			if(!s.Live) status("Connected",true);
			else if(!socket) {
				status("Linking",false);
				connect();
			}
		} catch {
			previous="";
			clear();
			draw({Phase:"standby"});
			status("Offline",false);
			$("hint").textContent="Waiting for the local host";
		}
		setTimeout(poll,700);
	}
	window.addEventListener("pagehide",clear);
	poll();
})();
