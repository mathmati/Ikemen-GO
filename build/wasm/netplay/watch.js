"use strict";
(() => {
	const $ = id => document.getElementById(id);
	const url = id => (location.protocol==="https:"?"wss://":"ws://")+location.host+"/watch?id="+encodeURIComponent(id);
	const room=window.roomUI;
	let source, viewer, watching, last="";
	function endStream(){
		source?.close();
		source=null;
	}
	// A silent, low frame rate view of the game. Never capture the screen,
	// overlay controls or match chat. Do no encoding while the room is empty.
	function publish(id) {
		const game=$("ikemen-canvas");
		if(!game.captureStream) return;
		const ws=source=new WebSocket(url(id)+"&publish=1");
		const video=document.createElement("video");
		video.muted=video.playsInline=true;
		const canvas=document.createElement("canvas");
		canvas.width=480;
		canvas.height=360;
		const ctx=canvas.getContext("2d",{alpha:false});
		let timer, encoding=false;
		function frame(){
			if(encoding || video.readyState<2 || ws.bufferedAmount>96000 || ws.readyState!==1) return;
			ctx.drawImage(video,0,0,480,360);
			encoding=true;
			canvas.toBlob(blob=>{
				encoding=false;
				if(blob && blob.size<=131072 && timer && ws.readyState===1) ws.send(blob);
			},"image/jpeg",.67);
		}
		function stop(){
			clearInterval(timer);
			timer=null;
			video.srcObject?.getTracks().forEach(t=>t.stop());
			video.srcObject=null;
		}
		ws.onmessage=({data})=>{
			if(!Number(data)) return stop();
			if(timer) return;
			try {
				video.srcObject=game.captureStream(12);
				video.play().catch(()=>{if(timer) ws.close()});
				timer=setInterval(frame,100);
			} catch {ws.close()}
		};
		ws.onclose=stop;
	}
	window.addEventListener("room-match",({detail})=>{
		stopWatching();
		if(detail.host && detail.feed) publish(detail.feed);
	});
	window.addEventListener("room-end",endStream);
	window.addEventListener("pagehide",()=>{endStream();stopWatching()});

	const panel=$("spectator"), picture=$("picture");
	function stopWatching(){
		const ws=viewer;
		viewer=watching=null;
		ws?.close();
		if(picture.src) URL.revokeObjectURL(picture.src);
		picture.removeAttribute("src");
		panel.hidden=true;
		$("live").hidden=!$("streams").childElementCount;
	}
	$("stop-watching").onclick=stopWatching;
	function tune(id,title){
		stopWatching();
		watching=id;
		panel.hidden=false;
		$("live").hidden=true;
		$("watch-title").textContent=title;
		$("watch-status").textContent="Joining live view…";
		const ws=viewer=new WebSocket(url(id));
		ws.onmessage=({data})=>{
			if(ws!==viewer || !data.size || data.size>131072) return;
			const previous=picture.src;
			picture.src=URL.createObjectURL(data.slice(0,data.size,"image/jpeg"));
			if(previous) URL.revokeObjectURL(previous);
			$("watch-status").textContent="Live · Silent";
		};
		ws.onclose=()=>{
			if(viewer===ws){
				stopWatching();
				room.note("Live view ended.");
			}
		};
		panel.scrollIntoView({block:"nearest"});
	}
	window.addEventListener("room-state",({detail:s})=>{
		if(room.playing) return;
		const feeds=s.Live||[];
		if(watching && !feeds.some(m=>m.ID===watching)) stopWatching();
		const key=JSON.stringify(feeds);
		if(key===last)return;
		last=key;
		$("streams").replaceChildren(...feeds.map(m=>{
			const btn=document.createElement("button");
			const title=room.name(m.P1)+" vs "+room.name(m.P2);
			btn.textContent="Watch "+title;
			btn.onclick=()=>tune(m.ID,title);
			return btn;
		}));
		$("live").hidden=!!watching||!feeds.length;
	});
})();
