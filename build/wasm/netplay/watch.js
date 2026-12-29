"use strict";
(() => {
	// Run the JPEG encoder in a worker when available. Browsers can
	// delay canvas.toBlob callbacks for a second in a covered window.
	if(typeof window==="undefined"){
		const canvas=new OffscreenCanvas(480,360);
		const ctx=canvas.getContext("2d",{alpha:false,willReadFrequently:true});
		self.onmessage=async({data:{image,quality}})=>{
			try {
				ctx.drawImage(image,0,0,480,360);
				self.postMessage(await canvas.convertToBlob({type:"image/jpeg",quality}));
			} catch {
				self.postMessage(null);
			} finally {
				image.close();
			}
		};
		return;
	}
	const $ = id => document.getElementById(id);
	const url = id => (location.protocol==="https:"?"wss://":"ws://")+location.host+"/watch?id="+encodeURIComponent(id);
	const room=window.roomUI;
	const retries=[350,750,1500,2700];
	let source, viewer, watching, last="", sendRetry, viewRetry, stalled;
	function endStream(){
		clearTimeout(sendRetry);
		source?.close();
		source=null;
	}
	// A silent view of the game. Never capture the screen,
	// overlay controls or match chat. Do no encoding while the room is empty.
	function publish(id,attempt=0) {
		const game=$("ikemen-canvas");
		if(!game.captureStream) return;
		const ws=source=new WebSocket(url(id)+"&publish=1");
		const video=document.createElement("video");
		video.muted=video.playsInline=true;
		const canvas=document.createElement("canvas");
		canvas.width=480;
		canvas.height=360;
		const ctx=canvas.getContext("2d",{alpha:false,willReadFrequently:true});
		// Share one encode across all spectators. Online games leave more
		// headroom for player traffic, especially on metered connections.
		const remote=location.protocol==="https:";
		const saver=navigator.connection?.saveData;
		const fps=saver ? 10 : remote ? 18 : 30;
		const quality=saver ? .45 : remote ? .54 : .62;
		const interval=1000/fps;
		const bytesPerMs=saver ? 125 : remote ? 225 : 375;
		let timer, encoder, encoding=false, next=0, previous=0, started=0;
		let fast=typeof VideoFrame==="function";
		function send(blob){
			encoding=false;
			if(!blob || blob.size>131072 || !timer || ws.readyState!==1 || ws.bufferedAmount>96000) return;
			ws.send(blob);
			// Space large JPEGs further apart. Never queue a second encode.
			next=Math.max(next,started+blob.size/bytesPerMs);
			if(performance.now()>=next) frame();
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
			// Coalesce the timer and the background wakeups into one capture.
			const now=performance.now();
			if(now<next) return;
			const count=video.getVideoPlaybackQuality?.().totalVideoFrames;
			if(count && count===previous && now-started<250) return;
			previous=count;
			started=now;
			next=Math.max(next+interval,now+interval*.75);
			encoding=true;
			if(encoder){
				const worker=encoder;
				if(fast){
					let image;
					try {
						image=new VideoFrame(video);
						worker.postMessage({image,quality},[image]);
						return;
					} catch {
						image?.close();
						fast=false;
					}
				}
				createImageBitmap(video).then(image=>{
					if(worker===encoder) worker.postMessage({image,quality},[image]);
					else image.close();
				}).catch(()=>{if(worker===encoder) stopEncoder()});
			} else {
				ctx.drawImage(video,0,0,480,360);
				const run=timer;
				canvas.toBlob(blob=>{ if(timer===run) send(blob); },"image/jpeg",quality);
			}
		}
		function stop(){
			window.removeEventListener("ikemen-peer-frame",frame);
			clearInterval(timer);
			stopEncoder();
			next=previous=0;
			timer=null;
			video.srcObject?.getTracks().forEach(t=>t.stop());
			video.srcObject=null;
		}
		ws.onmessage=({data})=>{
			if(ws!==source) return;
			attempt=0;
			if(!Number(data)) return stop();
			if(timer) return;
			try {
				video.srcObject=game.captureStream(fps*2);
				video.play().catch(()=>{if(timer) ws.close()});
				startEncoder();
				timer=setInterval(frame,Math.ceil(interval/3));
				window.addEventListener("ikemen-peer-frame",frame);
			} catch {ws.close()}
		};
		ws.onclose=()=>{
			stop();
			if(source!==ws) return;
			source=null;
			if(attempt<retries.length) sendRetry=setTimeout(()=>publish(id,attempt+1),retries[attempt]);
		};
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
		clearTimeout(viewRetry);
		clearTimeout(stalled);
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
		connect(id,0);
		panel.scrollIntoView({block:"nearest"});
	}
	function connect(id,attempt){
		if(watching!==id) return;
		const ws=viewer=new WebSocket(url(id));
		function waitForPicture(){
			clearTimeout(stalled);
			stalled=setTimeout(()=>{
				if(viewer===ws) {
					$("watch-status").textContent="Waiting for video…";
					ws.close();
				}
			},4000);
		}
		waitForPicture();
		ws.onmessage=({data})=>{
			if(ws!==viewer) return;
			if(data==="ended") return stopWatching();
			if(!data.size || data.size>131072) return;
			attempt=0;
			waitForPicture();
			const previous=picture.src;
			picture.src=URL.createObjectURL(data.slice(0,data.size,"image/jpeg"));
			if(previous) URL.revokeObjectURL(previous);
			$("watch-status").textContent="Live · Silent";
		};
		ws.onclose=()=>{
			if(viewer!==ws) return;
			clearTimeout(stalled);
			viewer=null;
			if(attempt>=retries.length){
				stopWatching();
				room.note("Live view unavailable. Try watching again.");
				return;
			}
			$("watch-status").textContent="Reconnecting live view…";
			viewRetry=setTimeout(()=>connect(id,attempt+1),retries[attempt]);
		};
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
