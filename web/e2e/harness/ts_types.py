"""Field lists of the API interfaces declared in web/src/api/types.

Only what the contract check needs: for each `export interface`, its fields
with optionality, nullability, array-ness and the interface they point to.
The parser relies on the files' prettier layout (two-space field indent).
"""

from __future__ import annotations

import re
from dataclasses import dataclass, field
from pathlib import Path

TYPES_DIR = Path(__file__).resolve().parents[2] / "src" / "api" / "types"

_INTERFACE = re.compile(r"^export interface (\w+)(?:<[^>]*>)?(?: extends ([^{]+))? \{$")
# Keys may be quoted: settings use dotted names ('alerts.storage_warn_pct').
_FIELD = re.compile(r"^  (?:readonly )?(?:'([^']+)'|\"([^\"]+)\"|(\w+))(\??):\s*(.*)$")
_ALIAS_INTERSECTION = re.compile(r"^export type (\w+) = (\w+) & \{ (.+) \}$")


@dataclass
class Field:
    name: str
    optional: bool
    type_text: str

    @property
    def nullable(self) -> bool:
        return bool(re.search(r"(^|\|\s*)null(\s*\||$)", self.type_text.strip()))

    @property
    def is_array(self) -> bool:
        core = self._core()
        return core.endswith("[]") or core.startswith(("Array<", "ReadonlyArray<"))

    @property
    def ref(self) -> str | None:
        """Interface the field (or its elements) points to, if any."""
        core = self._core().removesuffix("[]")
        m = re.fullmatch(r"(?:Readonly)?Array<(\w+)>", core)
        if m:
            core = m.group(1)
        return core if re.fullmatch(r"[A-Z]\w*", core) else None

    def _core(self) -> str:
        parts = [p.strip() for p in self.type_text.split("|") if p.strip() and p.strip() != "null"]
        return parts[0] if len(parts) == 1 else ""


@dataclass
class Interface:
    name: str
    fields: dict[str, Field] = field(default_factory=dict)
    extends: list[str] = field(default_factory=list)


def _bases(text: str) -> list[str]:
    # `extends Asset` or `extends A, B`; generic helpers (Omit<...>) are only
    # used by request/params types, which the check does not cover.
    return [b.strip() for b in text.split(",") if re.fullmatch(r"\s*\w+\s*", b)]


def load(types_dir: Path = TYPES_DIR) -> dict[str, Interface]:
    found: dict[str, Interface] = {}
    for path in sorted(types_dir.glob("*.ts")):
        lines = path.read_text().splitlines()
        i = 0
        while i < len(lines):
            line = lines[i]
            alias = _ALIAS_INTERSECTION.match(line)
            if alias:
                iface = Interface(alias.group(1), extends=[alias.group(2)])
                for part in alias.group(3).split(";"):
                    m = re.match(r"\s*(\w+)(\??):\s*(.+?)\s*$", part)
                    if m:
                        iface.fields[m.group(1)] = Field(m.group(1), bool(m.group(2)), m.group(3))
                found[iface.name] = iface
            m = _INTERFACE.match(line)
            if not m:
                i += 1
                continue
            iface = Interface(m.group(1), extends=_bases(m.group(2) or ""))
            i += 1
            while i < len(lines) and lines[i] != "}":
                fm = _FIELD.match(lines[i])
                if fm:
                    key = fm.group(1) or fm.group(2) or fm.group(3)
                    type_text = fm.group(5)
                    # Multi-line unions continue on deeper-indented lines.
                    while (not type_text or type_text.endswith("|")) and i + 1 < len(lines) and lines[i + 1].startswith("    "):
                        i += 1
                        type_text += " " + lines[i].strip()
                    iface.fields[key] = Field(key, bool(fm.group(4)), type_text.strip().lstrip("| "))
                i += 1
            found[iface.name] = iface
            i += 1
    # Flatten inheritance once everything is known.
    def resolve(name: str, seen: frozenset[str] = frozenset()) -> dict[str, Field]:
        iface = found.get(name)
        if not iface or name in seen:
            return {}
        merged: dict[str, Field] = {}
        for base in iface.extends:
            merged.update(resolve(base, seen | {name}))
        merged.update(iface.fields)
        return merged

    return {name: Interface(name, resolve(name)) for name in found}
