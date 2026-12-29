// Private hosts may serve compressed responses without a length header.
// Check the decoded module before starting Go, including on cache hits.
window.__ikemenLoadEngine = async function (imports, status, progress) {
	const {size, sha256} = window.__ikemenEngineFile;
	const path = "ikemen.wasm?v=" + sha256;
	const bytes = new Uint8Array(size);
	const percent = n => Math.floor(n * 100 / size) + "%";

	async function read(url, options, start, end, label) {
		const controller = new AbortController();
		let timer;
		const reset = () => {
			clearTimeout(timer);
			timer = setTimeout(() => controller.abort(), 30000);
		};
		reset();
		try {
			const res = await fetch(url, {...options, signal:controller.signal});
			const range = options.headers?.Range;
			if (res.status !== (range ? 206 : 200)) throw Error("HTTP " + res.status);
			if (range && res.headers.get("Content-Range") !== "bytes " + start + "-" + (end - 1) + "/" + size)
				throw Error("Unexpected engine range");
			const reader = res.body.getReader();
			let offset = start;
			for (;;) {
				const {done, value} = await reader.read();
				if (done) break;
				reset();
				if (offset + value.length > end) throw Error("Unexpected engine size");
				bytes.set(value, offset);
				offset += value.length;
				progress(offset / size);
				status(label + percent(offset));
			}
			if (offset !== end) throw Error("Incomplete engine download");
		} finally {
			clearTimeout(timer);
			controller.abort();
		}
	}

	async function verified() {
		status("Checking game engine…");
		const hash = new Uint8Array(await crypto.subtle.digest("SHA-256", bytes));
		return Array.from(hash, b => b.toString(16).padStart(2, "0")).join("") === sha256;
	}

	for (let attempt = 0; attempt < 3; attempt++) {
		progress(0);
		const label = ["Loading engine… ", "Retrying engine download… ", "Recovering in smaller parts… "][attempt];
		status(label + "0%");
		try {
			if (attempt < 2) {
				const url = attempt ? path + "&retry=" + Date.now() : path;
				await read(url, {cache:attempt ? "no-store" : "default"}, 0, size, label);
			} else {
				// Some connections drop large transfers even on a fresh request.
				const chunk = 2 * 1024 * 1024;
				for (let start = 0; start < size; start += chunk) {
					const end = Math.min(start + chunk, size);
					const headers = {Range:"bytes=" + start + "-" + (end - 1)};
					await read(path + "&part=" + start, {cache:"no-store", headers}, start, end, label);
				}
			}
			if (!await verified()) throw Error("Engine checksum mismatch");
		} catch (err) {
			console.warn("Engine download failed", attempt + 1, err.message);
			if (attempt < 2) continue;
			const message = "Couldn’t download the complete game engine. Check your connection and tap Back to lobby to retry.";
			window.__ikemenShowError(message);
			throw Error(message);
		}
		status("Starting engine…");
		return WebAssembly.instantiate(bytes, imports);
	}
};
