"""Run the packaged engine in a local test tab on the selected platform."""
import json
from http.server import ThreadingHTTPServer
from pathlib import Path
import subprocess
import sys
import time

base = Path(__file__).resolve().parents[2]
dist = base / "bin/Ikemen_GO-Web"
script = Path(__file__).with_name("browser-check.js").read_bytes()
index = (dist / "index.html").read_bytes().replace(b"</body>", b"<script>" + script + b"</script></body>")
sys.path.insert(0, str(dist))
from serve import Handler  # also sets the server's document root


class Check(Handler):
    result = None

    def log_message(self, *args):
        pass

    def do_GET(self):
        if self.path != "/":
            return super().do_GET()
        print("Loading the test page", flush=True)
        self.send_response(200)
        self.send_header("Content-Type", "text/html")
        self.send_header("Content-Length", str(len(index)))
        self.end_headers()
        self.wfile.write(index)

    def do_POST(self):
        length = int(self.headers.get("Content-Length", "0"))
        if self.path != "/__test" or not 0 < length <= 8192:
            self.send_error(400)
            return
        event = json.loads(self.rfile.read(length))
        print(json.dumps(event), flush=True)
        self.send_response(204)
        self.end_headers()
        if event["state"] in ("pass", "fail"):
            Check.result = event["state"]


with ThreadingHTTPServer(("127.0.0.1", 0), Check) as server:
    server.timeout = 1
    port = str(server.server_port)
    url = "http://127.0.0.1:" + port + "/"
    target = sys.argv[1]
    if target == "ios":
        subprocess.run(["xcrun", "simctl", "openurl", "booted", url], check=True)
    elif target == "macos":
        subprocess.run(["open", "-a", "Safari", url], check=True)
    elif target == "android":
        # Configure the disposable emulator only. A phone keeps its normal browser settings.
        if subprocess.check_output(["adb", "shell", "getprop", "ro.kernel.qemu"]).strip() == b"1":
            for command in [
                "wm dismiss-keyguard",
                "am force-stop com.android.chrome",
                "am set-debug-app --persistent com.android.chrome",
                "echo 'chrome --disable-fre --no-first-run --no-default-browser-check "
                "--disable-search-engine-choice-screen --enable-unsafe-swiftshader "
                "--ignore-gpu-blocklist' > /data/local/tmp/chrome-command-line",
            ]:
                subprocess.run(["adb", "shell", command], check=True)
        endpoint = "tcp:" + port
        subprocess.run(["adb", "reverse", endpoint, endpoint], check=True)
        subprocess.run(["adb", "shell", "am", "start", "-a", "android.intent.action.VIEW", "-d", url, "com.android.chrome"], check=True)
    else:
        raise SystemExit("Use ios, macos or android")
    deadline = time.monotonic() + 260
    while Check.result is None and time.monotonic() < deadline:
        server.handle_request()
    if Check.result != "pass":
        if target == "android":
            activity = subprocess.check_output(["adb", "shell", "dumpsys", "activity", "activities"], text=True)
            for line in activity.splitlines():
                if "ResumedActivity" in line or "topResumedActivity" in line:
                    print(line)
        raise SystemExit(Check.result or "Browser check timed out")
