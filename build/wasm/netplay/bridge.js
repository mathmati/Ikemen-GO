"use strict";
// Agree on a path before Ikemen is allowed to send its first packet.
window.__quickBridge = (room, direct) => new Promise((resolve, reject) => {
	const url = new URL("/bridge", location.href);
	url.protocol = location.protocol === "https:" ? "wss:" : "ws:";
	url.searchParams.set("room", room);
	const socket = new WebSocket(url);
	socket.binaryType = "arraybuffer";
	const timer = setTimeout(fail, 23500);
	function fail() {
		clearTimeout(timer);
		socket.close();
		reject(Error("The other player left or the connection timed out."));
	}
	socket.onclose = socket.onerror = fail;
	socket.onopen = () => socket.send(direct ? "direct" : "relay");
	socket.onmessage = ({data}) => {
		clearTimeout(timer);
		socket.onclose = socket.onerror = socket.onmessage = null;
		if (data === "direct" && direct) {
			socket.close();
			resolve(null);
		} else if (data === "relay") {
			resolve(relayChannels(socket));
		} else fail();
	};
});

// A private relay preserves the message boundaries expected by GGPO. It is
// ordered, so Internet congestion can add latency compared with WebRTC.
function relayChannels(socket) {
	const encoder = new TextEncoder();
	const decoder = new TextDecoder();
	const ports = ["ikemen-control","ggpo","ikemen-chat"].map((label, index) => {
		const port = new EventTarget();
		Object.assign(port, {
			label, readyState:"open", ordered:true,
			close() { socket.close(); },
			send(value) {
				const bytes = index === 2 ? encoder.encode(value) : new Uint8Array(value);
				const packet = new Uint8Array(bytes.length + 1);
				packet[0] = index;
				packet.set(bytes, 1);
				socket.send(packet);
			}
		});
		Object.defineProperty(port,"bufferedAmount",{get:() => socket.bufferedAmount});
		return port;
	});
	socket.onmessage = ({data}) => {
		if (!(data instanceof ArrayBuffer) || data.byteLength < 2) return socket.close();
		const index = new Uint8Array(data)[0];
		if (index > 2) return socket.close();
		const body = data.slice(1);
		ports[index].onmessage?.({data:index === 2 ? decoder.decode(body) : body});
	};
	socket.onclose = () => {
		for (const port of ports) {
			port.readyState = "closed";
			port.dispatchEvent(new Event("close"));
			port.onclose?.();
		}
	};
	return ports;
}

document.getElementById("copy").onclick = async () => {
	const msg = document.getElementById("copied");
	try {
		const code = sessionStorage.getItem("quick-invite");
		if (!code) throw Error();
		await navigator.clipboard.writeText(location.origin + "/#" + code);
		msg.textContent = "Invite copied";
	} catch {
		msg.textContent = "Use the player link in the host window";
	}
	setTimeout(() => { msg.textContent = ""; }, 4000);
};
