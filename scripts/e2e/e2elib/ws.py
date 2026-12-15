"""Tiny RFC 6455 WebSocket client (text frames only, no extensions).

Enough to subscribe to /api/v1/realtime/ws and collect events in a background
thread; the scenarios then assert on what was received.
"""

import base64
import json
import os
import socket
import struct
import threading
import time
import urllib.parse


class WSError(Exception):
    pass


class WSClient:
    def __init__(self, url, origin=None, timeout=10):
        u = urllib.parse.urlsplit(url)
        if u.scheme != "ws":
            raise WSError("only ws:// is supported")
        self.sock = socket.create_connection((u.hostname, u.port or 80), timeout=timeout)
        key = base64.b64encode(os.urandom(16)).decode()
        path = u.path + ("?" + u.query if u.query else "")
        lines = [
            f"GET {path} HTTP/1.1",
            f"Host: {u.netloc}",
            "Upgrade: websocket",
            "Connection: Upgrade",
            f"Sec-WebSocket-Key: {key}",
            "Sec-WebSocket-Version: 13",
        ]
        if origin:
            lines.append(f"Origin: {origin}")
        self.sock.sendall(("\r\n".join(lines) + "\r\n\r\n").encode())
        head = b""
        while b"\r\n\r\n" not in head:
            chunk = self.sock.recv(4096)
            if not chunk:
                raise WSError("connection closed during handshake")
            head += chunk
        head, self._buf = head.split(b"\r\n\r\n", 1)
        status_line = head.split(b"\r\n", 1)[0].decode()
        self.status = int(status_line.split()[1])
        if self.status != 101:
            self.sock.close()
            raise WSError(f"handshake refused: {status_line}")
        self.sock.settimeout(None)
        self.lock = threading.Lock()
        self.messages = []
        self.closed = False
        self.thread = threading.Thread(target=self._reader, daemon=True)
        self.thread.start()

    # -- frames --------------------------------------------------------------
    def _send_frame(self, opcode, payload):
        header = bytes([0x80 | opcode])
        n = len(payload)
        if n < 126:
            header += bytes([0x80 | n])
        elif n < 65536:
            header += bytes([0x80 | 126]) + struct.pack(">H", n)
        else:
            header += bytes([0x80 | 127]) + struct.pack(">Q", n)
        mask = os.urandom(4)
        masked = bytes(b ^ mask[i % 4] for i, b in enumerate(payload))
        with self.lock:
            self.sock.sendall(header + mask + masked)

    def _recv_exact(self, n):
        while len(self._buf) < n:
            chunk = self.sock.recv(65536)
            if not chunk:
                raise WSError("connection closed")
            self._buf += chunk
        out, self._buf = self._buf[:n], self._buf[n:]
        return out

    def _read_frame(self):
        b0, b1 = self._recv_exact(2)
        fin, opcode = b0 & 0x80, b0 & 0x0F
        n = b1 & 0x7F
        if n == 126:
            n = struct.unpack(">H", self._recv_exact(2))[0]
        elif n == 127:
            n = struct.unpack(">Q", self._recv_exact(8))[0]
        if b1 & 0x80:
            mask = self._recv_exact(4)
            data = bytes(b ^ mask[i % 4] for i, b in enumerate(self._recv_exact(n)))
        else:
            data = self._recv_exact(n)
        return fin, opcode, data

    def _reader(self):
        frags = b""
        try:
            while True:
                fin, opcode, data = self._read_frame()
                if opcode == 0x9:
                    self._send_frame(0xA, data)
                    continue
                if opcode == 0x8:
                    self.close_code = struct.unpack(">H", data[:2])[0] if len(data) >= 2 else None
                    break
                if opcode in (0x1, 0x0):
                    frags += data
                    if fin:
                        msg = json.loads(frags.decode())
                        frags = b""
                        with self.lock:
                            self.messages.append(msg)
        except (OSError, WSError, ValueError):
            pass
        self.closed = True

    # -- API -----------------------------------------------------------------
    def send_json(self, obj):
        self._send_frame(0x1, json.dumps(obj).encode())

    def subscribe(self, *topics):
        self.send_json({"type": "subscribe", "topics": list(topics)})

    def events(self, name=None, topic=None):
        with self.lock:
            msgs = list(self.messages)
        return [
            m for m in msgs
            if m.get("type") == "event"
            and (name is None or m.get("event") == name)
            and (topic is None or m.get("topic") == topic)
        ]

    def wait_event(self, pred, timeout):
        deadline = time.monotonic() + timeout
        while time.monotonic() < deadline:
            for m in self.events():
                if pred(m):
                    return m
            time.sleep(0.2)
        return None

    def close(self):
        try:
            self._send_frame(0x8, struct.pack(">H", 1000))
        except OSError:
            pass
        try:
            self.sock.close()
        except OSError:
            pass


def connect(client, base, topics, origin=None):
    """Obtain a ticket with `client` and open a subscribed WebSocket."""
    r = client.post("/api/v1/realtime/ticket")
    if r.status != 200:
        raise WSError(f"ticket: {r}")
    ws_base = base.replace("http://", "ws://", 1)
    ws = WSClient(f"{ws_base}/api/v1/realtime/ws?ticket={urllib.parse.quote(r.body['ticket'])}", origin=origin)
    ws.subscribe(*topics)
    return ws
