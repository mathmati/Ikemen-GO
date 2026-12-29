"use strict";
(() => {
	// Run the JPEG encoder in a worker when available. Browsers can
	// delay canvas.toBlob callbacks for a second in a covered window.
	if(typeof window==="undefined"){
		const canvas=new OffscreenCanvas(480,360);
		const ctx=canvas.getContext("2d",{alpha:false});
		self.onmessage=async({data})=>{
			try {
				ctx.drawImage(data,0,0,480,360);
				self.postMessage(await canvas.convertToBlob({type:"image/jpeg",quality:.67}));
			} catch {
				self.postMessage(null);
			} finally {
				data.close();
			}
		};
		return;
	}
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
		let timer, encoder, encoding=false, lastFrame=-Infinity;
		function send(blob){
			encoding=false;
			if(blob && blob.size<=131072 && timer && ws.readyState===1) ws.send(blob);
		}
		function stopEncoder(){
			encoder?.terminate();
			encoder=null;
			encoding=false;
		}
		function startEncoder(){
			if(!window.Worker || !window.createImageBitmap || !window.OffscreenCanvas?.prototype.convertToBlob) return;
			try {
				encoder=new Worker("./watch.js");
				encoder.onmessage=({data})=>data ? send(data) : stopEncoder();
				encoder.onerror=stopEncoder;
			} catch { stopEncoder(); }
		}
		function frame(){
			if(encoding || video.readyState<2 || ws.bufferedAmount>96000 || ws.readyState!==1) return;
			// Keep captures near ten per second even when both wakeups fire.
			const now=performance.now();
			if(now-lastFrame<95) return;
			lastFrame=now;
			encoding=true;
			if(encoder){
				const worker=encoder;
				createImageBitmap(video).then(image=>{
					if(worker===encoder) worker.postMessage(image,[image]);
					else image.close();
				}).catch(()=>{if(worker===encoder) stopEncoder()});
			} else {
				ctx.drawImage(video,0,0,480,360);
				canvas.toBlob(send,"image/jpeg",.67);
			}
		}
		function stop(){
			window.removeEventListener("ikemen-peer-frame",frame);
			clearInterval(timer);
			stopEncoder();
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
				startEncoder();
				timer=setInterval(frame,100);
				window.addEventListener("ikemen-peer-frame",frame);
			} catch {ws.close()}
		};
		ws.onclose=stop;
	}
	window.addEventListener("room-match",({detail})=>{
		stopWatching();
		if(detail.host && detail.feed) {
			window.addEventListener("room-playing",()=>publish(detail.feed),{once:true});
		}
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
