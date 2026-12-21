"""Loopback test fixture only. Never expose http.server to a network."""
import http.client
import http.server
import ssl
import sys
import threading
import time

front, backend = map(int, sys.argv[1:3])
if not all(1024 < p <= 65535 for p in (front, backend)) or front == backend:
    sys.exit(2)

limits = {"/v1/" + k: n for k, n in {
    "login": 4096, "register": 4096, "account": 4096, "account-recovery": 4096,
    "my-devices": 1024, "pair": 1024, "capabilities": 1024,
    "packages": 1024, "package-info": 1024, "bridge": 1024,
    "profile": 1 << 20, "extras": 1 << 20,
    "order": 2 << 20, "sync": 2 << 20,
}.items()}
ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
ctx.minimum_version = ssl.TLSVersion.TLSv1_2
ctx.load_cert_chain("leaf.pem", "leaf.key")
lock = threading.Lock()


class Handler(http.server.BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_GET(self):
        self.send_error(405)

    def do_POST(self):
        # Match the unnormalized request target. Do not proxy arbitrary headers.
        path = self.requestline.split()[1]
        if path not in limits:
            return self.send_error(404)
        lengths = self.headers.get_all("Content-Length", [])
        if ("Transfer-Encoding" in self.headers or len(lengths) != 1
                or not lengths[0].isascii() or not lengths[0].isdigit()
                or len(lengths[0]) > 9):
            return self.send_error(400)
        size = int(lengths[0])
        if size > limits[path]:
            return self.send_error(413)
        auth = self.headers.get_all("Authorization", [])
        if len(auth) > 1:
            return self.send_error(400)
        body = self.rfile.read(size)
        if len(body) != size:
            return self.send_error(400)
        headers = {"Content-Type": "application/json"}
        if auth:
            headers["Authorization"] = auth[0]
        conn = http.client.HTTPConnection("127.0.0.1", backend, timeout=120)
        try:
            conn.request("POST", path, body, headers)
            res = conn.getresponse()
            self.send_response(res.status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Cache-Control", "no-store")
            self.send_header("Connection", "close")
            caps = res.getheader("X-Cloudy-Capabilities")
            if caps:
                self.send_header("X-Cloudy-Capabilities", caps)
            self.end_headers()
            sent = 0
            while block := res.read(32768):
                self.wfile.write(block)
                sent += len(block)
            with lock:
                print(time.time_ns(), path, res.status, size, sent, flush=True)
        finally:
            conn.close()


class LocalServer(http.server.ThreadingHTTPServer):
    allow_reuse_address = False
    request_queue_size = 32

    def finish_request(self, sock, addr):
        sock.settimeout(15)
        with ctx.wrap_socket(sock, server_side=True) as client:
            super().finish_request(client, addr)

    def handle_error(self, request, client_address):
        # Handshake failures and disconnected test clients never dump requests.
        pass


with LocalServer(("127.0.0.1", front), Handler) as server:
    server.serve_forever()
