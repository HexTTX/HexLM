import os

class KeyStore:
    """XOR-masked key storage (similar to C++ KeyStore but cross-platform)."""

    def __init__(self):
        self._data: bytes = b""
        self._mask: bytes = b""

    def set(self, value: str) -> None:
        self.clear()
        if not value:
            return
        raw = value.encode("utf-8")
        self._mask = os.urandom(len(raw))
        self._data = bytes(a ^ b for a, b in zip(raw, self._mask))

    def get(self) -> str:
        if not self._data:
            return ""
        raw = bytes(a ^ b for a, b in zip(self._data, self._mask))
        return raw.decode("utf-8")

    @property
    def empty(self) -> bool:
        return not self._data

    def clear(self) -> None:
        self._data = b""
        self._mask = b""
