"use strict";
(async () => {
	if (location.search==="?removed") {
		document.getElementById("status").textContent="The organiser removed this session.";
		return;
	}
	const key = location.hash.slice(1);
	history.replaceState(null, "", "/");
	if (!/^[A-Za-z0-9]{52}$/.test(key)) return;
	const status = document.getElementById("status");
	status.textContent = "Checking your invitation…";
	try {
		const response = await fetch("/enter", {method:"POST",body:key,cache:"no-store"});
		if (!response.ok) throw Error();
		try { sessionStorage.setItem("quick-invite", response.headers.get("X-Player-Invite") || ""); } catch {}
		location.replace("/find.html");
	} catch {
		status.textContent = "This invitation is invalid or expired. Ask the host for a new link.";
	}
})();
