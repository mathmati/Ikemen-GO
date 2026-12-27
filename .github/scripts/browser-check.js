// Injected only in the local browser check. A real phone can run the normal build.
(async () => {
    const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
    const check = (ok, message) => { if (!ok) throw new Error(message); };
    const report = (state, detail) => fetch("/__test", {
        method: "POST",
        headers: {"Content-Type": "application/json"},
        body: JSON.stringify({state, detail})
    });
    function touch(target, id, horizontal = 0.5) {
        const rect = target.getBoundingClientRect();
        check(rect.width && rect.height, "Control has no area");
        const event = new Event("touchstart", {bubbles: true, cancelable: true});
        Object.defineProperty(event, "changedTouches", {value: [{
            identifier: id, clientX: rect.x + rect.width * horizontal, clientY: rect.y + rect.height / 2
        }]});
        target.dispatchEvent(event);
    }
    try {
        await report("starting", navigator.userAgent);
        const started = Date.now();
        const error = document.getElementById("error");
        while (!window.__ikemenFPS && !error.textContent && Date.now() - started < 100000) await wait(300);
        check(!error.textContent, error.textContent);
        check(window.__ikemenFPS > 0, "No engine frames");
        const canvas = document.getElementById("ikemen-canvas");
        const gl = canvas.getContext("webgl2");
        check(gl && !gl.isContextLost(), "WebGL 2 unavailable");
        check(window.AudioContext || window.webkitAudioContext, "Web Audio unavailable");
        check(await window.__ikemenLoader.readFile("/ikemen/data/select.def"), "Roster not mounted");
        const controls = window.__ikemenTouch;
        controls.show();
        await wait(300);
        const pad = document.querySelector(".itc-dpad");
        touch(pad, 1, 0.85);
        touch(document.querySelector('[data-code="KeyZ"]'), 2);
        await wait(250);
        check(controls.state().sort().join() === "ArrowRight,KeyZ", "Combined input");
        window.dispatchEvent(new Event("blur"));
        check(!controls.state().length, "Held input after blur");
        touch(pad, 3, 0.85);
        check(controls.state().includes("ArrowRight"), "D-pad did not recover");
        window.dispatchEvent(new Event("blur"));
        await wait(1200);
        check(!error.textContent, error.textContent);
        check(gl.getError() === gl.NO_ERROR, "WebGL error");
        if (!sessionStorage.getItem("reloaded")) {
            localStorage.setItem("ikemenfs:/:/ikemen/save/check.txt", btoa("reload"));
            sessionStorage.setItem("reloaded", "1");
            await report("reloading", "Boot, rendering and synthetic touches passed");
            location.reload();
            return;
        }
        check(await window.__ikemenLoader.readFile("/ikemen/save/check.txt") === "reload", "Saved file lost");
        localStorage.removeItem("ikemenfs:/:/ikemen/save/check.txt");
        sessionStorage.removeItem("reloaded");
        await report("pass", "Boot, WebGL 2, Web Audio API, ZIP, touch, focus and saved file reload");
    } catch (err) {
        await report("fail", String(err).slice(0, 1200));
    }
})();
