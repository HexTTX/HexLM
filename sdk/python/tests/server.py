"""The real terminal server from internal/sdktest/cmd/testserver, for the end-to-end tests.

It prints one JSON line with its address and keys, serves until its stdin closes, and takes
control calls under /_test/.
"""

from __future__ import annotations

import json
import os
import shutil
import subprocess
import tempfile
import unittest
import urllib.request
from typing import Any

from hexlm import HexlmConfig

PASSWORD = "Correct-Horse-9"

# The control routes are on 127.0.0.1; a system proxy must not see them.
_OPENER = urllib.request.build_opener(urllib.request.ProxyHandler({}))


class TestServer:
    def __init__(self) -> None:
        exe = os.environ.get("HEXLM_TEST_SERVER", "")
        if not os.path.isfile(exe):
            raise unittest.SkipTest("HEXLM_TEST_SERVER does not name the test server")
        self._process = subprocess.Popen(
            [exe], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL
        )
        assert self._process.stdout is not None
        hello = json.loads(self._process.stdout.readline())
        self.url: str = hello["url"]
        self.software_id: str = hello["software_id"]
        self.version_id: str = hello["version_id"]
        self.version_key: str = hello["version_key"]
        self.code_sign_key: str = hello["code_sign_key"]
        self.public_base_url: str = hello["public_base_url"]

    def config(self, store_dir: str) -> HexlmConfig:
        """A config for this server that keeps its chain under `store_dir` and starts at once."""
        return HexlmConfig(
            server_url=self.url,
            software_id=self.software_id,
            version_id=self.version_id,
            version_key=self.version_key,
            store_dir=store_dir,
            start_jitter=0,
        )

    def call(self, method: str, path: str, body: Any = None) -> dict[str, Any]:
        data = None if method == "GET" else json.dumps(body or {}).encode()
        request = urllib.request.Request(
            self.url + path, data=data, method=method,
            headers={"Content-Type": "application/json"},
        )
        with _OPENER.open(request, timeout=10) as response:
            value = json.loads(response.read())
        if value.get("error"):
            raise AssertionError(f"{path}: {value['error']}")
        return value

    def count(self, path: str) -> int:
        return int(self.call("GET", path).get("count", -1))

    def queue(self, user_name: str, content: str) -> None:
        self.call("POST", "/_test/messages", {"user_name": user_name, "content": content})

    def register_dog(self, key_ver: str, public_key: str, serial: str) -> None:
        self.call("POST", "/_test/dogs", {"key_ver": key_ver, "public_key": public_key,
                                          "serial": serial})

    def close(self) -> None:
        assert self._process.stdin is not None
        self._process.stdin.close()
        try:
            self._process.wait(15)
        except subprocess.TimeoutExpired:
            self._process.kill()
        if self._process.stdout is not None:
            self._process.stdout.close()


class ServerTestCase(unittest.TestCase):
    """Gives each test its own server and a temporary directory, both removed afterwards."""

    def setUp(self) -> None:
        self.server = TestServer()
        self.addCleanup(self.server.close)
        self.dir = tempfile.mkdtemp(prefix="hexlm-py-")
        self.addCleanup(shutil.rmtree, self.dir, True)

    def path(self, name: str) -> str:
        return os.path.join(self.dir, name)
