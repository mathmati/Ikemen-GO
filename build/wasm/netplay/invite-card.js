"use strict";

// All invitation data stays in this browser. Use the player key returned by
// /enter even when the organiser is making the card.
async function drawInvite(canvas, address) {
	const qr = qrcode(0, "H");
	qr.addData(address, "Byte");
	qr.make();
	const n = qr.getModuleCount();
	const unit = Math.floor(1080 / (n + 12));
	const side = unit * (n + 12);
	canvas.width = side;
	canvas.height = side + 336;
	const ctx = canvas.getContext("2d");
	const ink = "#0b1120", orange = "#ff805b", teal = "#68dfd4";
	ctx.fillStyle = ink;
	ctx.fillRect(0, 0, side, canvas.height);
	function stripe(x, color) {
		ctx.fillStyle = color;
		ctx.beginPath();
		ctx.moveTo(x, 0);
		ctx.lineTo(x+44, 0);
		ctx.lineTo(x-48, 184);
		ctx.lineTo(x-92, 184);
		ctx.fill();
	}
	for (let i = 0; i < 3; ++i) {
		stripe(52+i*58, orange);
		stripe(side-166+i*58, teal);
	}
	ctx.font = 'italic 1000 86px "Arial Black", Arial, sans-serif';
	const label = "IKEMEN ", x = (side - ctx.measureText(label+"GO").width)/2;
	ctx.fillStyle = "white";
	ctx.fillText(label, x, 124);
	ctx.fillStyle = orange;
	ctx.fillText("GO", x+ctx.measureText(label).width, 124);
	ctx.fillStyle = "white";
	ctx.fillRect(0, 184, side, side);
	ctx.save();
	ctx.translate(unit*6, 184+unit*6);
	for (let row = 0; row < n; row++) {
		for (let col = 0; col < n; col++) {
			if (!qr.isDark(row, col)) continue;
			ctx.fillStyle = row < 7 && col < 7 ? "#792610" :
				(row < 7 && col >= n-7 || col < 7 && row >= n-7) ? "#074846" : ink;
			ctx.fillRect(col*unit, row*unit, unit, unit);
		}
	}
	// Keep all finders, timing lines and six full quiet modules intact.
	const icon = new Image();
	icon.src = "ikemen.svg";
	try {
		await icon.decode();
		const width = (2*Math.floor(n*.075)+1)*unit, inset = (n*unit-width)/2;
		ctx.fillStyle = "white";
		ctx.fillRect(inset, inset, width, width);
		ctx.drawImage(icon, inset+unit/2, inset+unit/2, width-unit, width-unit);
	} catch { /* Keep the code usable if the optional image is missing. */ }
	ctx.restore();
	ctx.textAlign = "center";
	ctx.fillStyle = teal;
	ctx.font = "bold 46px Arial, sans-serif";
	const local = new URL(address).hostname === "127.0.0.1";
	ctx.fillText(local ? "THIS PC ONLY  /  LOCAL TEST" : "SCAN TO JOIN  /  PRIVATE ROOM", side/2, side+255);
	ctx.fillStyle = "#c2cbdd";
	ctx.font = "24px Arial, sans-serif";
	ctx.fillText("Ikemen GO icon by Cylia Margatroid  ·  creativecommons.org/licenses/by/3.0", side/2, side+302);
}

(() => {
	const el = id => document.getElementById(id);
	const dialog = el("invite-card");
	el("dismiss-card").onclick = () => dialog.close();
	el("qr").onclick = async () => {
		const note = el("card-note");
		el("save-card").hidden = el("share-card").hidden = el("invite-code").hidden = true;
		note.textContent = "Preparing invitation…";
		dialog.showModal();
		try {
			const code = sessionStorage.getItem("quick-invite");
			if (!/^[A-Z2-7]{52}$/.test(code)) throw Error();
			const canvas = el("invite-code");
			await drawInvite(canvas, location.origin + "/#" + code);
			canvas.hidden = false;
			note.textContent = location.hostname === "127.0.0.1" ?
				"This PC only. Choose Internet in Host.cmd to invite a phone." :
				"Anyone with this code can join until the room closes. Share privately.";
			canvas.toBlob(blob => {
				if (!blob) return;
				el("save-card").hidden = false;
				el("save-card").onclick = () => {
					const link = document.createElement("a");
					link.href = URL.createObjectURL(blob);
					link.download = "Ikemen-GO-invite.png";
					link.click();
					setTimeout(() => URL.revokeObjectURL(link.href), 30000);
				};
				const files = [new File([blob], "Ikemen-GO-invite.png", {type:"image/png"})];
				if (!navigator.canShare?.({files})) return;
				el("share-card").hidden = false;
				el("share-card").onclick = async () => {
					try { await navigator.share({files}); }
					catch (e) { if (e.name !== "AbortError") note.textContent = "Save the image and send it privately."; }
				};
			});
		} catch {
			note.textContent = "Reopen your invitation or use the player link in the host window.";
		}
	};
})();
