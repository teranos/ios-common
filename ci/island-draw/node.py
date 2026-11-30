# "immediate feedback on the activity itself on press"
# 「[Opus 5.5] A node on this Mac for the island to press: it holds every press six seconds, so pending is」
# 「[Opus 5.5] seen, then answers done, or refused with a whole Error as laye refuses one.」
import http.server, json, sys, time

refuse = sys.argv[2] == "fail"
refused = {"id": "laye-press-1", "severity": "warn", "context": {"surface": "collected", "region": "did:key:zA"},
           "title": "nothing waits for did:key:zA at this laye", "why": "it was canceled before this press",
           "location": "crates/laye-front/src/collected.rs:682",
           "trace": ["laye did what google:1 asked of what waits for did:key:zA",
                     "laye took google:1's cancel on laye/waits from the island"],
           "at": "2026-11-30T00:00:00Z", "source": "laye", "code": {"domain": "a2ui.org", "reason": "EXECUTION_ERROR"}}

class Node(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        self.rfile.read(int(self.headers.get("Content-Length", 0)))
        print("pressed", self.path, flush=True)
        time.sleep(6)
        body = json.dumps(refused if refuse else {"done": True}).encode()
        self.send_response(409 if refuse else 200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

http.server.HTTPServer(("127.0.0.1", int(sys.argv[1])), Node).serve_forever()
