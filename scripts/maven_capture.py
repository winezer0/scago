"""Freeze public Maven response bytes shared by independent CLI captures."""

from dataclasses import dataclass
import hashlib
from http.client import HTTPException
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
from pathlib import Path
import threading
from urllib.error import HTTPError, URLError
from urllib.parse import unquote, urlsplit
from urllib.request import urlopen
from xml.sax.saxutils import escape


MAX_RESOURCE_BYTES = 64 << 20
MAX_ENVIRONMENT_BYTES = 1 << 20
REQUEST_TIMEOUT = 30
STATUS_FROZEN = {200, 404, 410}
ONLINE_VERSION = 3


@dataclass(frozen=True)
class ReplayOptions:
    timeout: float = 60
    repository: str = ""
    environment: dict | None = None


def validate_repository(address):
    parsed = urlsplit(address)
    if (parsed.scheme not in {"http", "https"} or not parsed.hostname or
            parsed.username or parsed.password or parsed.query or parsed.fragment):
        raise ValueError("repository must be an explicit anonymous HTTP(S) URL")
    return address.rstrip("/") + "/"


def read_environment(filename):
    path = Path(filename)
    if path.stat().st_size > MAX_ENVIRONMENT_BYTES:
        raise ValueError("Maven environment exceeds byte limit")
    return validate_environment(json.loads(path.read_text(encoding="utf-8")))


def validate_environment(value):
    if not isinstance(value, dict) or set(value) - {"jdk", "os", "profiles", "properties"}:
        raise ValueError("unsupported Maven environment fields for aligned capture")
    if not isinstance(value.get("jdk"), str) or not value["jdk"].strip():
        raise ValueError("aligned capture requires an explicit target JDK")
    target_os = value.get("os", {})
    # The current typed target derives OS families from name; family is not a
    # field shared with the candidate reader. Reject it before starting engines.
    if (not isinstance(target_os, dict) or set(target_os) - {"name", "arch", "version"}
            or any(not isinstance(v, str) for v in target_os.values())):
        raise ValueError("invalid target OS")
    profiles, properties = value.get("profiles", []), value.get("properties", {})
    if not isinstance(profiles, list) or any(not isinstance(v, str) for v in profiles):
        raise ValueError("invalid explicit profiles")
    if not isinstance(properties, dict) or any(not isinstance(v, str) for v in properties.values()):
        raise ValueError("invalid user properties")
    return json.loads(json.dumps(value))


class RepositoryCapture:
    """Serve first accepted bytes per resource; transient failures remain retryable.

    This is a public repository fixture recorder, not an OS network sandbox.
    Resource files use hashed names; no upstream path is used as a disk path.
    """

    def __init__(self, upstream, directory):
        self.upstream = validate_repository(upstream)
        self.directory = Path(directory)
        self.records, self.attempts = {}, []
        self.lock = threading.Lock()

    def __enter__(self):
        self.directory.mkdir()
        owner = self

        class Handler(BaseHTTPRequestHandler):
            def do_GET(self):
                self.respond(True)

            def do_HEAD(self):
                self.respond(False)

            def respond(self, include_body):
                status, body, content_type = owner.resource(self.path)
                try:
                    self.send_response(status)
                    self.send_header("Content-Type", content_type)
                    self.send_header("Content-Length", str(len(body)))
                    self.end_headers()
                    if include_body:
                        self.wfile.write(body)
                except (BrokenPipeError, ConnectionResetError, ConnectionAbortedError):
                    pass  # The caller may have exhausted its own request deadline.

            def log_message(self, *args):
                pass

        self.server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()
        self.address = f"http://127.0.0.1:{self.server.server_port}/"
        return self

    def resource(self, resource):
        parsed = urlsplit(resource)
        if (parsed.scheme or parsed.netloc or parsed.query or parsed.fragment or
                not resource.startswith("/") or "\\" in resource or
                any(v in {".", ".."} for v in unquote(parsed.path).split("/"))):
            return 400, b"invalid resource", "text/plain"
        # Serialize only recorder reads. Both engines receive the same frozen
        # response for each successful/terminal resource even with concurrent GETs.
        with self.lock:
            if resource in self.records:
                record = self.records[resource]
                return record["status"], (self.directory / record["body"]).read_bytes(), record["content_type"]
            try:
                response = urlopen(self.upstream + resource.lstrip("/"), timeout=REQUEST_TIMEOUT)
            except HTTPError as error:
                response = error
            except (OSError, URLError):
                self.attempts.append({"resource": resource, "status": 502})
                return 502, b"upstream unavailable", "text/plain"
            try:
                with response:
                    status = response.status
                    content_type = response.headers.get("Content-Type", "application/octet-stream")
                    body = response.read(MAX_RESOURCE_BYTES + 1)
            except (OSError, HTTPException):
                status, body, content_type = 502, b"upstream read failed", "text/plain"
            if len(body) > MAX_RESOURCE_BYTES:
                status, body, content_type = 502, b"resource limit", "text/plain"
            self.attempts.append({"resource": resource, "status": status})
            if status in STATUS_FROZEN:
                fingerprint = hashlib.sha256(body).hexdigest()
                filename = fingerprint + ".body"
                (self.directory / filename).write_bytes(body)
                self.records[resource] = {"resource": resource, "status": status, "sha256": fingerprint,
                                          "body": filename, "content_type": content_type}
            return status, body, content_type

    def __exit__(self, *args):
        self.server.shutdown()
        self.server.server_close()
        self.thread.join(timeout=10)
        manifest = {"upstream": self.upstream, "resources": sorted(self.records.values(), key=lambda x: x["resource"]),
                    "attempts": self.attempts}
        (self.directory / "manifest.json").write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")


def write_target_configuration(workspace, options):
    """Materialize explicit settings and the same target inputs for each CLI."""
    environment = workspace / "environment.json"
    environment.write_text(json.dumps(options.environment) + "\n", encoding="utf-8")
    settings = workspace / "settings.xml"
    settings.write_text("<settings><localRepository>" + escape(str(workspace / "home" / ".m2" / "repository")) +
                        "</localRepository><mirrors><mirror><id>capture</id><mirrorOf>*</mirrorOf><url>" +
                        escape(options.repository) + "</url></mirror></mirrors></settings>", encoding="utf-8")
    return environment, settings
