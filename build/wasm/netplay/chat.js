"use strict";
(() => {
	const $ = id => document.getElementById(id);
	const room = window.roomUI;
	const panel = $("room-chat"), lines = $("room-lines"), text = $("room-text");
	const note = msg => $("room-status").textContent=msg;
	let previous="", seen=0;
	let hidden=new Set();
	try { hidden=new Set(JSON.parse(sessionStorage.getItem("hidden-players") || "[]")); } catch {}
	async function send(action) {
		try {
			await room.send(action);
			note("");
			return true;
		} catch(e) { note(e.message);return false; }
	}
	function refresh(s) {
		if(room.playing) return;
		panel.hidden=false;
		const muted=s.Players.find(p=>p.ID===s.Me)?.Muted;
		text.disabled=$("send-room").disabled=$("replies").hidden=muted;
		text.placeholder=muted?"Muted by the organiser":"Message everyone in this room";
		const messages=(s.Messages||[]).filter(m=>!hidden.has(m.Player));
		if(panel.open) seen=messages.at(-1)?.Seq || 0;
		const fresh=messages.filter(m=>m.Seq>seen).length;
		$("unread").textContent=fresh?fresh+" new":"";
		const key=JSON.stringify([s.Host,messages,s.Players.map(p=>[p.Name,p.Muted]),Array.from(hidden)]);
		if(previous===key) return;
		previous=key;
		const atEnd=lines.scrollHeight-lines.scrollTop-lines.clientHeight<20;
		lines.replaceChildren(...messages.map(m=>{
			const li=document.createElement("li"), sender=document.createElement("b");
			sender.textContent=m.Player===s.Me?"You":m.Name;
			li.append(sender,document.createTextNode("  "+m.Text));
			return li;
		}));
		if(atEnd) lines.scrollTop=lines.scrollHeight;
		$("clear-room").hidden=!s.Host;
		const select=$("chat-player"), selected=select.value;
		select.replaceChildren(...s.Players.filter(p=>p.ID!==s.Me).map(p=>
			new Option(p.Name+(p.Muted?" · Muted":""),String(p.ID))));
		if([...select.options].some(o=>o.value===selected))select.value=selected;
		$("chat-tools").hidden=!select.options.length;
		$("moderate").hidden=$("remove-session").hidden=!s.Host;
		select.onchange=()=>{
			const id=+select.value;
			$("ignore").textContent=hidden.has(id)?"Show messages":"Hide messages";
			$("moderate").textContent=s.Players.find(p=>p.ID===id)?.Muted?"Unmute in room":"Mute in room";
		};
		select.onchange();
	}
	$("ignore").onclick=()=>{
		const id=+$("chat-player").value;
		if(hidden.has(id))hidden.delete(id);else hidden.add(id);
		try {sessionStorage.setItem("hidden-players",JSON.stringify([...hidden]));} catch {}
		refresh(room.state);
	};
	$("moderate").onclick=()=>{
		const id=+$("chat-player").value;
		const muted=room.state.Players.find(p=>p.ID===id)?.Muted;
		send({Action:muted?"unmute":"mute",Target:id});
	};
	$("remove-session").onclick=()=>{
		const id=+$("chat-player").value;
		if(confirm("Remove "+room.name(id)+" from this room? This ends their session. Anyone with the invite can still open a new one.")) {
			send({Action:"removeSession",Target:id});
		}
	};
	for (const button of $("replies").children) {
		button.onclick=()=>send({Action:"say",Text:button.textContent});
	}
	$("clear-room").onclick=()=>{
		if(confirm("Clear room chat for everyone?")) send({Action:"clear"});
	};
	$("say").onsubmit=async event=>{
		event.preventDefault();
		const value=text.value;
		if(!value.trim())return;
		if(await send({Action:"say",Text:value})) {
			if(text.value===value) text.value="";
			lines.scrollTop=lines.scrollHeight;
		}
	};
	panel.ontoggle=()=>{
		if(panel.open) {
			refresh(room.state);
			lines.scrollTop=lines.scrollHeight;
		}
	};
	window.addEventListener("room-state",e=>refresh(e.detail));
	window.addEventListener("room-match",()=>{panel.hidden=true});
})();
