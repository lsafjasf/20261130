"""Example plugins demonstrating enumerable parameters and hidden state."""

from __future__ import annotations

import hashlib
import random
from typing import Any

from .plugin import PluginBase, values_equal
from .report import CheckStatus


class NoiseGeneratorPlugin(PluginBase):
    """Audio plugin whose sound also depends on a hidden random table.

    ``seed`` is not part of the enumerable parameters: a snapshot must save
    and restore it, otherwise the restored session keeps the current session's
    noise table and sounds different.
    """

    def __init__(self, seed: int = 0, table_size: int = 16) -> None:
        self.plugin_id = "noise-generator"
        self.plugin_version = "1.2.0"
        self._table_size = table_size
        self._parameters: dict[str, Any] = {"gain": 0.5, "mix": 1.0}
        self._seed = seed
        self._noise_table = self._build_table(seed)

    def _build_table(self, seed: int) -> list[float]:
        rng = random.Random(seed)
        return [rng.uniform(-1.0, 1.0) for _ in range(self._table_size)]

    def enumerate_parameters(self) -> list[str]:
        return list(self._parameters)

    def get_parameter(self, name: str) -> Any:
        return self._parameters[name]

    def set_parameter(self, name: str, value: Any) -> None:
        if name not in self._parameters:
            raise KeyError(name)
        self._parameters[name] = value

    def export_state(self) -> dict[str, Any]:
        return {
            "seed": self._seed,
            "noise_table": list(self._noise_table),
            "table_checksum": self._checksum(self._noise_table),
        }

    def import_state(self, state: dict[str, Any]) -> None:
        self._seed = state["seed"]
        self._noise_table = list(state["noise_table"])

    def verify_state_entry(
        self, name: str, saved: Any, current: Any
    ) -> CheckStatus:
        if name == "table_checksum":
            expected_checksum = self._checksum(self._noise_table)
            if current != expected_checksum:
                return CheckStatus.MISMATCH
            if saved != expected_checksum:
                # The live table does not match the saved table's checksum.
                return CheckStatus.MISMATCH
            return CheckStatus.OK
        if name == "noise_table":
            if values_equal(saved, current):
                return CheckStatus.OK
            return CheckStatus.MISMATCH
        return super().verify_state_entry(name, saved, current)

    @staticmethod
    def _checksum(table: list[float]) -> str:
        digest = hashlib.sha256()
        for value in table:
            digest.update(repr(value).encode("utf-8"))
        return digest.hexdigest()


class GainPlugin(PluginBase):
    """Small plugin with only enumerable parameters."""

    def __init__(self) -> None:
        self.plugin_id = "gain"
        self.plugin_version = "3.0.1"
        self._parameters: dict[str, Any] = {"level_db": -6.0, "bypass": False}

    def enumerate_parameters(self) -> list[str]:
        return list(self._parameters)

    def get_parameter(self, name: str) -> Any:
        return self._parameters[name]

    def set_parameter(self, name: str, value: Any) -> None:
        if name not in self._parameters:
            raise KeyError(name)
        self._parameters[name] = value

    def export_state(self) -> dict[str, Any]:
        return {}

    def import_state(self, state: dict[str, Any]) -> None:
        if state:
            raise ValueError("GainPlugin has no hidden state")


class OpaqueStatePlugin(PluginBase):
    """Plugin that cannot prove equality for one of its state entries."""

    def __init__(self) -> None:
        self.plugin_id = "opaque"
        self.plugin_version = "0.1.0"
        self._blob = "manufacturer-private-data"

    def enumerate_parameters(self) -> list[str]:
        return []

    def get_parameter(self, name: str) -> Any:
        raise KeyError(name)

    def set_parameter(self, name: str, value: Any) -> None:
        raise KeyError(name)

    def export_state(self) -> dict[str, Any]:
        return {"blob": self._blob}

    def import_state(self, state: dict[str, Any]) -> None:
        self._blob = state["blob"]

    def verify_state_entry(
        self, name: str, saved: Any, current: Any
    ) -> CheckStatus:
        if name == "blob":
            # The blob format is undocumented; equality cannot be established.
            return CheckStatus.UNKNOWN
        return CheckStatus.UNKNOWN
