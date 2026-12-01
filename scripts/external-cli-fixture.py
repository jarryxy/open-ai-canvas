#!/usr/bin/env python3
"""Loopback-only protocol fixture. It returns local test media, never calls a model."""
import argparse
import base64
import http.server
import json
import pathlib
import threading
import time
import urllib.parse


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--port", type=int, default=18082)
    parser.add_argument("--media-dir", type=pathlib.Path, required=True)
    args = parser.parse_args()
    media = args.media_dir.resolve()
    counts = {"image": 0, "video": 0, "audio": 0}
    lock = threading.Lock()
    started = {}

    class Handler(http.server.BaseHTTPRequestHandler):
        def log_message(self, *_):
            pass  # Do not log prompt bodies, authorization headers or credentials.

        def send(self, content, content_type="application/json", status=200):
            if isinstance(content, dict):
                content = json.dumps(content).encode()
            self.send_response(status)
            self.send_header("Content-Type", content_type)
            self.send_header("Content-Length", str(len(content)))
            self.end_headers()
            self.wfile.write(content)

        def do_POST(self):
            size = int(self.headers.get("Content-Length", "0"))
            if size > 32 << 20:
                return self.send({"error": "too large"}, status=413)
            self.rfile.read(size)
            path = urllib.parse.urlparse(self.path).path
            if path.endswith("/images/generations") or path.endswith("/images/edits"):
                with lock:
                    counts["image"] += 1
                return self.send({"data": [{"b64_json": base64.b64encode((media / "fixture.png").read_bytes()).decode()}]})
            if path.endswith("/audio/speech"):
                with lock:
                    counts["audio"] += 1
                return self.send((media / "fixture.mp3").read_bytes(), "audio/mpeg")
            if path.endswith("/videos"):
                with lock:
                    counts["video"] += 1
                    task_id = "fixture_video_" + str(counts["video"])
                    started[task_id] = time.monotonic()
                return self.send({"id": task_id, "status": "queued"})
            self.send({"error": "fixture route not found"}, status=404)

        def do_GET(self):
            path = urllib.parse.urlparse(self.path).path
            if path == "/counts":
                return self.send(counts.copy())
            if path.endswith("/content"):
                return self.send((media / "fixture.mp4").read_bytes(), "video/mp4")
            if "/videos/" in path:
                task_id = path.rsplit("/", 1)[-1]
                if task_id not in started:
                    return self.send({"error": "unknown task"}, status=404)
                # Leave time for a CLI wait timeout and continuation with the same task.
                status = "completed" if time.monotonic() - started[task_id] > 12 else "in_progress"
                return self.send({"id": task_id, "status": status, "progress": 50 if status != "completed" else 100})
            self.send({"error": "fixture route not found"}, status=404)

    http.server.ThreadingHTTPServer(("127.0.0.1", args.port), Handler).serve_forever()


if __name__ == "__main__":
    main()
