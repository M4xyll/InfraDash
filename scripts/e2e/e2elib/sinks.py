"""Local HTTP servers used as outbound targets by the scenarios.

* RecordingSink records every request (webhook notification receiver).
* JSONServer serves a mutable JSON document (generic HTTP anti-DDoS provider).

Both bind 127.0.0.1 on a free port and run in daemon threads.
"""

import json
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer


class _Server:
    def __init__(self, handler_cls):
        self.httpd = ThreadingHTTPServer(("127.0.0.1", 0), handler_cls)
        self.httpd.owner = self
        self.port = self.httpd.server_address[1]
        self.url = f"http://127.0.0.1:{self.port}"
        self.thread = threading.Thread(target=self.httpd.serve_forever, daemon=True)
        self.thread.start()

    def stop(self):
        self.httpd.shutdown()
        self.httpd.server_close()


class _RecordingHandler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_POST(self):
        n = int(self.headers.get("Content-Length") or 0)
        body = self.rfile.read(n)
        owner = self.server.owner
        with owner.lock:
            owner.requests.append({"path": self.path, "headers": dict(self.headers), "body": body, "at": time.time()})
        self.send_response(204)
        self.end_headers()


class RecordingSink(_Server):
    def __init__(self):
        self.lock = threading.Lock()
        self.requests = []
        super().__init__(_RecordingHandler)

    def snapshot(self):
        with self.lock:
            return list(self.requests)

    def wait(self, pred, timeout):
        deadline = time.monotonic() + timeout
        while time.monotonic() < deadline:
            for r in self.snapshot():
                if pred(r):
                    return r
            time.sleep(0.25)
        return None


class _JSONHandler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_GET(self):
        owner = self.server.owner
        with owner.lock:
            owner.hits.append({"path": self.path, "headers": dict(self.headers)})
            doc = json.dumps(owner.document).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(doc)))
        self.end_headers()
        self.wfile.write(doc)


class JSONServer(_Server):
    def __init__(self, document):
        self.lock = threading.Lock()
        self.document = document
        self.hits = []
        super().__init__(_JSONHandler)

    def set(self, document):
        with self.lock:
            self.document = document
