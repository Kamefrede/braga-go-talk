#!/usr/bin/env python3
"""A fake OpenAI-compatible chat endpoint for checking Pi's plumbing without an API key.

Every request gets the streamed reply "Done." and is logged (message roles, the
OpenRouter `provider` routing field and the last user-role text) to the file given
as the second argument.
Usage: python3 fake_openai.py <port> <log-file>
"""

import json
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

PORT, LOG = int(sys.argv[1]), sys.argv[2]


def text_of(content):
    if isinstance(content, str):
        return content
    return " ".join(part.get("text", "") for part in content or [] if isinstance(part, dict))


class Handler(BaseHTTPRequestHandler):
    def do_POST(self):
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        messages = body.get("messages", [])
        users = [m for m in messages if m.get("role") == "user"]
        with open(LOG, "a") as fh:
            fh.write(json.dumps({
                "path": self.path,
                "model": body.get("model"),
                "provider": body.get("provider"),
                "roles": [m.get("role") for m in messages],
                "system_chars": sum(len(text_of(m.get("content"))) for m in messages if m.get("role") in ("system", "developer")),
                "system_text": " ".join(text_of(m.get("content")) for m in messages if m.get("role") in ("system", "developer")),
                "last_user": text_of(users[-1].get("content"))[:400] if users else None,
            }) + "\n")
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.end_headers()
        chunks = [
            {"choices": [{"index": 0, "delta": {"role": "assistant", "content": "Done."}, "finish_reason": None}]},
            {"choices": [{"index": 0, "delta": {}, "finish_reason": "stop"}],
             "usage": {"prompt_tokens": 100, "completion_tokens": 2, "total_tokens": 102}},
        ]
        for chunk in chunks:
            chunk.update({"id": "fake", "object": "chat.completion.chunk", "model": body.get("model")})
            self.wfile.write(f"data: {json.dumps(chunk)}\n\n".encode())
        self.wfile.write(b"data: [DONE]\n\n")

    def log_message(self, *args):
        pass


ThreadingHTTPServer(("127.0.0.1", PORT), Handler).serve_forever()
