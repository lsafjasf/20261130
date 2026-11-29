"""Snapshot capture and restore engine."""

from __future__ import annotations

import json
from dataclasses import dataclass
from pathlib import Path
from typing import Any, Iterable

from .plugin import Plugin, values_equal
from .report import (
    CheckResult,
    CheckStatus,
    PluginRestoreResult,
    RestoreReport,
)

SNAPSHOT_FORMAT_VERSION = 1


@dataclass(frozen=True)
class PluginSnapshot:
    """Saved data for one plugin."""

    version: str
    parameters: dict[str, Any]
    state: dict[str, Any]

    def to_dict(self) -> dict[str, Any]:
        return {
            "version": self.version,
            "parameters": dict(self.parameters),
            "state": dict(self.state),
        }

    @classmethod
    def from_dict(cls, data: dict[str, Any]) -> "PluginSnapshot":
        return cls(
            version=str(data["version"]),
            parameters=dict(data.get("parameters", {})),
            state=dict(data.get("state", {})),
        )


@dataclass(frozen=True)
class Snapshot:
    """Full engineering snapshot."""

    plugins: dict[str, PluginSnapshot]
    format_version: int = SNAPSHOT_FORMAT_VERSION

    def to_dict(self) -> dict[str, Any]:
        return {
            "format_version": self.format_version,
            "plugins": {
                plugin_id: plugin_snapshot.to_dict()
                for plugin_id, plugin_snapshot in sorted(self.plugins.items())
            },
        }

    @classmethod
    def from_dict(cls, data: dict[str, Any]) -> "Snapshot":
        if data.get("format_version") != SNAPSHOT_FORMAT_VERSION:
            raise ValueError(
                "Unsupported snapshot format version: "
                f"{data.get('format_version')!r}"
            )
        plugins = {
            plugin_id: PluginSnapshot.from_dict(plugin_data)
            for plugin_id, plugin_data in data.get("plugins", {}).items()
        }
        return cls(plugins=plugins)

    def save(self, path: str | Path) -> None:
        Path(path).write_text(
            json.dumps(self.to_dict(), indent=2, sort_keys=True),
            encoding="utf-8",
        )

    @classmethod
    def load(cls, path: str | Path) -> "Snapshot":
        return cls.from_dict(json.loads(Path(path).read_text(encoding="utf-8")))


class SnapshotEngine:
    """Captures plugin snapshots and restores them with per-item checks."""

    def __init__(self, plugins: Iterable[Plugin]) -> None:
        self._plugins: dict[str, Plugin] = {}
        for plugin in plugins:
            if plugin.plugin_id in self._plugins:
                raise ValueError(f"Duplicate plugin id: {plugin.plugin_id}")
            self._plugins[plugin.plugin_id] = plugin

    def capture(self) -> Snapshot:
        plugins: dict[str, PluginSnapshot] = {}
        for plugin_id, plugin in self._plugins.items():
            parameters = {
                name: plugin.get_parameter(name)
                for name in plugin.enumerate_parameters()
            }
            plugins[plugin_id] = PluginSnapshot(
                version=plugin.plugin_version,
                parameters=parameters,
                state=plugin.export_state(),
            )
        return Snapshot(plugins=plugins)

    def restore(
        self,
        snapshot: Snapshot,
        *,
        allow_version_mismatch: bool = False,
    ) -> RestoreReport:
        report = RestoreReport()
        for plugin_id, saved in snapshot.plugins.items():
            report.results.append(
                self._restore_plugin(
                    plugin_id,
                    saved,
                    allow_version_mismatch=allow_version_mismatch,
                )
            )
        return report

    def _restore_plugin(
        self,
        plugin_id: str,
        saved: PluginSnapshot,
        *,
        allow_version_mismatch: bool,
    ) -> PluginRestoreResult:
        result = PluginRestoreResult(plugin_id=plugin_id)
        plugin = self._plugins.get(plugin_id)
        if plugin is None:
            result.checks.append(
                CheckResult(
                    kind="plugin",
                    name=plugin_id,
                    status=CheckStatus.MISSING,
                    detail="Plugin is not present in the current session.",
                )
            )
            return result

        if not plugin.is_compatible_version(saved.version):
            result.checks.append(
                CheckResult(
                    kind="version",
                    name="plugin_version",
                    status=CheckStatus.VERSION_MISMATCH,
                    detail=(
                        f"Saved with {saved.version}, "
                        f"current is {plugin.plugin_version}."
                    ),
                )
            )
            if not allow_version_mismatch:
                # Fail closed: never apply state whose version is unverified.
                return result

        self._restore_parameters(plugin, saved, result)
        self._restore_state(plugin, saved, result)
        return result

    def _restore_parameters(
        self,
        plugin: Plugin,
        saved: PluginSnapshot,
        result: PluginRestoreResult,
    ) -> None:
        enumerable = set(plugin.enumerate_parameters())
        for name, saved_value in saved.parameters.items():
            if name not in enumerable:
                result.checks.append(
                    CheckResult(
                        kind="parameter",
                        name=name,
                        status=CheckStatus.UNKNOWN,
                        detail="Parameter is not enumerable by this plugin.",
                    )
                )
                continue
            try:
                plugin.set_parameter(name, saved_value)
                current_value = plugin.get_parameter(name)
            except Exception as exc:  # noqa: BLE001 - record, never pass silently
                result.checks.append(
                    CheckResult(
                        kind="parameter",
                        name=name,
                        status=CheckStatus.ERROR,
                        detail=str(exc),
                    )
                )
                continue
            status = (
                CheckStatus.OK
                if values_equal(saved_value, current_value)
                else CheckStatus.MISMATCH
            )
            result.checks.append(
                CheckResult(
                    kind="parameter",
                    name=name,
                    status=status,
                    detail=None
                    if status is CheckStatus.OK
                    else f"saved={saved_value!r}, current={current_value!r}",
                )
            )

    def _restore_state(
        self,
        plugin: Plugin,
        saved: PluginSnapshot,
        result: PluginRestoreResult,
    ) -> None:
        known_entries = set(plugin.state_entry_names())
        try:
            plugin.import_state(dict(saved.state))
        except Exception as exc:  # noqa: BLE001 - record, never pass silently
            for name in saved.state:
                result.checks.append(
                    CheckResult(
                        kind="state",
                        name=name,
                        status=CheckStatus.ERROR,
                        detail=f"import_state failed: {exc}",
                    )
                )
            return

        try:
            current_state = plugin.export_state()
        except Exception as exc:  # noqa: BLE001 - cannot verify anything
            for name in saved.state:
                result.checks.append(
                    CheckResult(
                        kind="state",
                        name=name,
                        status=CheckStatus.ERROR,
                        detail=f"export_state failed: {exc}",
                    )
                )
            return

        for name, saved_value in saved.state.items():
            if name not in known_entries:
                result.checks.append(
                    CheckResult(
                        kind="state",
                        name=name,
                        status=CheckStatus.UNKNOWN,
                        detail="Hidden state entry is unknown to this plugin.",
                    )
                )
                continue
            current_value = current_state.get(name)
            try:
                status = plugin.verify_state_entry(
                    name, saved_value, current_value
                )
            except Exception as exc:  # noqa: BLE001
                result.checks.append(
                    CheckResult(
                        kind="state",
                        name=name,
                        status=CheckStatus.ERROR,
                        detail=f"verify_state_entry failed: {exc}",
                    )
                )
                continue
            if not isinstance(status, CheckStatus):
                status = CheckStatus.UNKNOWN
            result.checks.append(
                CheckResult(
                    kind="state",
                    name=name,
                    status=status,
                    detail=None
                    if status is CheckStatus.OK
                    else f"saved={saved_value!r}, current={current_value!r}",
                )
            )
