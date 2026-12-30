from contextlib import closing, contextmanager
import hashlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from http.client import HTTPConnection, IncompleteRead
import json
from pathlib import Path
import tempfile
import threading
import unittest
from unittest.mock import MagicMock, patch
from urllib.request import urlopen

import maven_capture as capture
import run_scans as replay
from test_run_scans import bundle


@contextmanager
def upstream(responses):
    hits = []

    class Handler(BaseHTTPRequestHandler):
        def do_GET(self):
            hits.append(self.path)
            status, body = responses[min(len(hits) - 1, len(responses) - 1)]
            self.send_response(status)
            self.end_headers()
            self.wfile.write(body)

        def log_message(self, *args):
            pass

    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        yield f"http://127.0.0.1:{server.server_port}/", hits
    finally:
        server.shutdown()
        server.server_close()
        thread.join(timeout=10)


class MavenCaptureTests(unittest.TestCase):
    def test_head_and_get_share_frozen_status_headers_and_bytes(self):
        for status in [200, 404, 410]:
            for methods in [("HEAD", "GET"), ("GET", "HEAD")]:
                with self.subTest(status=status, methods=methods), tempfile.TemporaryDirectory() as temporary:
                    with upstream([(status, b"first bytes"), (200, b"changed bytes")]) as (address, hits):
                        with capture.RepositoryCapture(address, Path(temporary) / "metadata") as server:
                            with closing(HTTPConnection("127.0.0.1", server.server.server_port)) as connection:
                                for method in methods:
                                    connection.request(method, "/g/a/1/a-1.pom")
                                    response = connection.getresponse()
                                    self.assertEqual(response.status, status)
                                    self.assertEqual(response.getheader("Content-Length"), "11")
                                    self.assertEqual(response.read(), b"" if method == "HEAD" else b"first bytes")
                            self.assertEqual(len(server.records), 1)
                        self.assertEqual(hits, ["/g/a/1/a-1.pom"])

    def test_disconnected_client_does_not_break_response_recording(self):
        with tempfile.TemporaryDirectory() as temporary:
            with capture.RepositoryCapture("https://repo.example/", Path(temporary) / "metadata") as server:
                handler = object.__new__(server.server.RequestHandlerClass)
                handler.path = "/g/a/1/a-1.pom"
                handler.send_response = MagicMock()
                handler.send_header = MagicMock()
                handler.end_headers = MagicMock()
                handler.wfile = MagicMock()
                for error in [BrokenPipeError, ConnectionResetError, ConnectionAbortedError]:
                    with self.subTest(error=error), patch.object(server, "resource", return_value=(200, b"bytes", "text/plain")):
                        handler.wfile.write.side_effect = error()
                        handler.do_GET()

    def test_incomplete_upstream_read_is_retryable_and_not_frozen(self):
        response = MagicMock()
        response.__enter__.return_value = response
        response.read.side_effect = IncompleteRead(b"partial", 8)
        with tempfile.TemporaryDirectory() as temporary:
            server = capture.RepositoryCapture("https://repo.example/", Path(temporary) / "metadata")
            with patch.object(capture, "urlopen", return_value=response):
                self.assertEqual(server.resource("/g/a.pom")[0], 502)
            self.assertEqual(server.records, {})
            response.__exit__.assert_called_once()

    def test_freezes_actual_response_bytes_and_terminal_absence(self):
        for status in [200, 404, 410]:
            with self.subTest(status=status), tempfile.TemporaryDirectory() as temporary:
                root = Path(temporary)
                with upstream([(status, b"first bytes"), (200, b"changed bytes")]) as (address, hits):
                    with capture.RepositoryCapture(address, root / "metadata") as server:
                        first = server.resource("/g/a/1/a-1.pom")
                        second = server.resource("/g/a/1/a-1.pom")
                        self.assertEqual(first, second)
                        self.assertEqual(first[0], status)
                        self.assertEqual(first[1], b"first bytes")
                    self.assertEqual(len(hits), 1)
                manifest = json.loads((root / "metadata/manifest.json").read_text())
                record = manifest["resources"][0]
                self.assertEqual(record["sha256"], hashlib.sha256(b"first bytes").hexdigest())
                self.assertEqual((root / "metadata" / record["body"]).read_bytes(), b"first bytes")

    def test_transient_failure_recovers_and_oversize_is_not_accepted(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            with upstream([(503, b"retry"), (200, b"accepted")]) as (address, hits):
                with capture.RepositoryCapture(address, root / "metadata") as server:
                    self.assertEqual(server.resource("/metadata.xml")[0], 503)
                    self.assertEqual(server.resource("/metadata.xml")[1], b"accepted")
                    self.assertEqual(server.resource("/metadata.xml")[1], b"accepted")
                    self.assertEqual(len(hits), 2)
                    with patch.object(capture, "MAX_RESOURCE_BYTES", 1):
                        self.assertEqual(server.resource("/large.jar")[0], 502)
                        self.assertNotIn("/large.jar", server.records)

    def test_rejects_ambiguous_repository_resource_and_target_inputs(self):
        for address in ["file:///tmp/repo", "https://user:password@host/repo", "https://host/repo?token=secret"]:
            with self.assertRaises(ValueError):
                capture.validate_repository(address)
        for environment in [{}, {"jdk": 17}, {"jdk": "17", "profiles": {}},
                            {"jdk": "17", "os": {"host": "native"}},
                            {"jdk": "17", "os": {"family": "windows"}},
                            {"jdk": "17", "properties": {"x": 1}}]:
            with self.assertRaises(ValueError):
                capture.validate_environment(environment)
        with tempfile.TemporaryDirectory() as temporary:
            server = capture.RepositoryCapture("https://repo.example/", Path(temporary) / "metadata")
            for resource in ["//different-host/pom.xml", "/../outside", "/%2e%2e/outside", "/pom.xml?token=secret"]:
                self.assertEqual(server.resource(resource)[0], 400)
            self.assertEqual(server.attempts, [])

    def test_all_three_engines_receive_same_target_and_repository_snapshot(self):
        environment = {"jdk": "17", "os": {"name": "Linux", "arch": "amd64"}, "profiles": ["production", "!legacy"], "properties": {"revision": "1"}}
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            frozen, source = root / "frozen", root / "source"
            frozen.mkdir()
            source.mkdir()
            bundle(frozen)
            (source / "pom.xml").write_text("<project/>")
            candidate = root / "scago.exe"
            candidate.write_bytes(b"candidate")
            observed = []

            def process(command, workspace, env, timeout):
                self.assertNotIn("--offline", command)
                self.assertNotIn("-offline", command)
                target = json.loads((workspace / "environment.json").read_text())
                self.assertEqual(target, environment)
                if workspace.name == "opensca":
                    cfg = json.loads((workspace / "config.json").read_text())
                    self.assertEqual(cfg["java"]["profiles"], environment["profiles"])
                    address = cfg["repo"]["maven"][0]["url"]
                elif workspace.name == "murphysec":
                    import xml.etree.ElementTree as ET
                    address = ET.fromstring((workspace / "settings.xml").read_text()).findtext("mirrors/mirror/url")
                else:
                    address = command[command.index("-repo") + 1]
                with urlopen(address + "g/a/1/a-1.pom") as response:
                    observed.append(response.read())
                replay.write_json(workspace / replay.INVENTORY_NAME, {"format": "scago-inventory-json", "schema_version": replay.INVENTORY_SCHEMAS[workspace.name], "components": [{}]})
                return {"exit_code": 0, "failure_reason": ""}

            with upstream([(200, b"fixed metadata"), (200, b"changed metadata")]) as (address, hits):
                with patch.object(replay, "run_process", side_effect=process):
                    report = replay.replay(frozen, source, root / "capture", candidate, capture.ReplayOptions(30, address, environment))
                self.assertEqual(hits, ["/g/a/1/a-1.pom"])
            self.assertEqual(observed, [b"fixed metadata"] * 3)
            self.assertEqual(report["schema_version"], 3)
            self.assertEqual(report["network_policy"], "recorded_public_repository")
            self.assertEqual([e["status"] for e in report["executions"]], ["complete"] * 3)
            self.assertEqual(report["maven_environment"], environment)
            self.assertEqual(report["metadata_manifest_sha256"], replay.digest(root / "capture/metadata/manifest.json"))
            self.assertTrue(report["original_source_unchanged"])


if __name__ == "__main__":
    unittest.main()
