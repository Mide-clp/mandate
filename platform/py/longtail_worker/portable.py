"""The portable schema form and its local check. They are opt in.

No provider enforces a schema as an app writes it. The structured outputs of
Anthropic refuse string and number bounds. The JSON mode of DeepSeek checks
only that the reply is JSON (its strict tools refuse lengths and item
counts). The constrained decoding of Gemini ignores maxLength. Thus an app
that opts in writes one portable form, the gateway trims it for each
provider, and the app checks the full rules locally:

- `portable(schema)`: each property is listed in `required`. A value that was
  optional becomes nullable (`anyOf: [T, {"type": "null"}]`).
  `additionalProperties: false` on each object. `$ref` inlined.
- `problems(schema)`: sentences for each place where a schema breaks that form.
- `for_provider(schema, provider)`: the copy that a provider accepts. Each
  keyword that it refuses or ignores is removed and stated in the
  description of the field instead, so the model still reads it.
- `validate(value, schema)`: the full rules (types, enums, required,
  additionalProperties, lengths, ranges, item counts, patterns, anyOf), as
  sentences that a corrective prompt can quote. Empty when the value passes.
- `complete_checked(...)`: one single shot with the schema form of the
  provider (and, on request, a cached system prompt). It is checked locally
  against the full schema and the cross field rules of the caller, with one
  corrective retry that quotes the errors.

Nothing here changes a call that does not use it.
"""
from __future__ import annotations

import copy
import json
import re
from collections.abc import Callable
from dataclasses import dataclass, field
from typing import Any

from .models import Choice

NULL = {"type": "null"}

# What each provider refuses or ignores. It is removed from the copy of the
# provider and stated in the description.
TRIM: dict[str, tuple[str, ...]] = {
    "anthropic": ("minLength", "maxLength", "minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum",
                  "multipleOf", "minItems", "maxItems", "pattern"),
    "deepseek": ("minLength", "maxLength", "minItems", "maxItems", "pattern"),
    # Gemini rejects exclusiveMinimum and exclusiveMaximum in responseJsonSchema (400 INVALID_ARGUMENT).
    "google": ("minLength", "maxLength", "exclusiveMinimum", "exclusiveMaximum", "pattern"),
}

SAY = {
    "minLength": "at least {} characters", "maxLength": "at most {} characters",
    "minimum": "at least {}", "maximum": "at most {}",
    "exclusiveMinimum": "more than {}", "exclusiveMaximum": "less than {}", "multipleOf": "a multiple of {}",
    "minItems": "at least {} items", "maxItems": "at most {} items", "pattern": "matching the pattern {}",
}


# --- the portable form ---

def _inline(node: Any, defs: dict[str, Any], seen: tuple[str, ...] = ()) -> Any:
    if isinstance(node, list):
        return [_inline(v, defs, seen) for v in node]
    if not isinstance(node, dict):
        return node
    ref = node.get("$ref")
    if isinstance(ref, str):
        name = ref.rsplit("/", 1)[-1]
        if name in seen:
            raise ValueError(f"$ref {ref} is recursive; the portable form cannot inline it")
        if name not in defs:
            raise ValueError(f"$ref {ref} names no definition")
        merged = {**defs[name], **{k: v for k, v in node.items() if k != "$ref"}}
        return _inline(merged, defs, seen + (name,))
    return {k: _inline(v, defs, seen) for k, v in node.items() if k not in ("$defs", "definitions")}


def _nullable(prop: dict[str, Any]) -> dict[str, Any]:
    t = prop.get("type")
    if t == "null" or (isinstance(t, list) and "null" in t):
        return prop
    if "anyOf" in prop:
        if not any(isinstance(o, dict) and o.get("type") == "null" for o in prop["anyOf"]):
            prop = {**prop, "anyOf": [*prop["anyOf"], NULL]}
        return prop
    if prop.get("enum") is not None and "type" not in prop:
        return {**prop, "enum": [*prop["enum"], *([] if None in prop["enum"] else [None])]}
    outer = {k: prop[k] for k in ("description", "title") if k in prop}
    inner = {k: v for k, v in prop.items() if k not in ("description", "title", "default")}
    return {**outer, "anyOf": [inner, NULL]}


def _port(node: Any) -> Any:
    if isinstance(node, list):
        return [_port(v) for v in node]
    if not isinstance(node, dict):
        return node
    out = {k: _port(v) for k, v in node.items() if k != "default"}
    if out.get("type") == "object" or "properties" in out:
        props = out.get("properties") or {}
        was = set(node.get("required") or [])
        out["properties"] = {k: (v if k in was else _nullable(v)) for k, v in props.items()}
        out["required"] = list(props)
        out["additionalProperties"] = False
    return out


def portable(schema: dict[str, Any]) -> dict[str, Any]:
    """The portable form of a JSON schema (a new dict. The input does not change)."""
    defs = {**(schema.get("definitions") or {}), **(schema.get("$defs") or {})}
    return _port(_inline(copy.deepcopy(schema), defs))


def problems(schema: dict[str, Any]) -> list[str]:
    """The places where a schema breaks the portable form, as sentences."""
    out: list[str] = []

    def walk(node: Any, path: str) -> None:
        if isinstance(node, list):
            for i, v in enumerate(node):
                walk(v, f"{path}[{i}]")
            return
        if not isinstance(node, dict):
            return
        if "$ref" in node:
            out.append(f"{path or 'the schema'} uses $ref; inline it")
        if node.get("type") == "object" or "properties" in node:
            props = list((node.get("properties") or {}))
            missing = [p for p in props if p not in (node.get("required") or [])]
            if missing:
                out.append(f"{path or 'the schema'} leaves {', '.join(missing)} out of required; "
                           "list every property and make an optional one nullable")
            if node.get("additionalProperties") is not False:
                out.append(f"{path or 'the schema'} needs additionalProperties: false")
        for k, v in node.items():
            if k == "properties" and isinstance(v, dict):
                for pk, pv in v.items():
                    walk(pv, f"{path}.{pk}" if path else pk)
            elif isinstance(v, (dict, list)) and k not in ("enum", "const", "required"):
                walk(v, f"{path}/{k}" if path else k)
    walk(schema, "")
    return out


def for_provider(schema: dict[str, Any], provider: str) -> dict[str, Any]:
    """The copy of a portable schema that a provider accepts. Each keyword that
    it refuses or ignores is removed and stated in the description instead."""
    drop = TRIM.get(provider, ())

    def walk(node: Any) -> Any:
        if isinstance(node, list):
            return [walk(v) for v in node]
        if not isinstance(node, dict):
            return node
        said = [SAY[k].format(json.dumps(node[k]) if k == "pattern" else node[k]) for k in drop if k in node]
        if provider == "anthropic" and node.get("minItems") in (0, 1):
            said = [s for s in said if not s.startswith("at least ") or "items" not in s]
        out: dict[str, Any] = {}
        for k, v in node.items():
            if k in drop and not (provider == "anthropic" and k == "minItems" and v in (0, 1)):
                continue
            if k == "properties" and isinstance(v, dict):
                out[k] = {pk: walk(pv) for pk, pv in v.items()}
            elif k in ("enum", "const", "required"):
                out[k] = v
            else:
                out[k] = walk(v) if isinstance(v, (dict, list)) else v
        if said:
            note = "; ".join(said)
            out["description"] = f"{out['description'].rstrip('. ')}. {note[:1].upper() + note[1:]}." \
                if out.get("description") else note[:1].upper() + note[1:] + "."
        return out
    return walk(copy.deepcopy(schema))


# --- the local check ---

def _type_ok(value: Any, t: str) -> bool:
    if t == "null":
        return value is None
    if t == "boolean":
        return isinstance(value, bool)
    if t == "integer":
        return isinstance(value, int) and not isinstance(value, bool) or (isinstance(value, float) and value.is_integer())
    if t == "number":
        return isinstance(value, (int, float)) and not isinstance(value, bool)
    if t == "string":
        return isinstance(value, str)
    if t == "array":
        return isinstance(value, list)
    if t == "object":
        return isinstance(value, dict)
    return True


def _where(path: str) -> str:
    return path or "the reply"


def validate(value: Any, schema: dict[str, Any], path: str = "") -> list[str]:
    """Each way that `value` breaks `schema`, as sentences. Empty when it passes."""
    if schema is True or not isinstance(schema, dict):
        return []
    out: list[str] = []
    w = _where(path)
    if "anyOf" in schema or "oneOf" in schema:
        options = schema.get("anyOf") or schema.get("oneOf") or []
        results = [validate(value, o, path) for o in options]
        passing = [r for r in results if not r]
        if not passing:
            if value is None and not any(isinstance(o, dict) and o.get("type") == "null" for o in options):
                out.append(f"{w} is null but may not be")
            else:
                best = min(results, key=len) if results else []
                out.extend(best or [f"{w} matches none of its allowed forms"])
        elif "oneOf" in schema and len(passing) > 1:
            out.append(f"{w} matches more than one of its forms")
    for sub in schema.get("allOf") or []:
        out.extend(validate(value, sub, path))
    t = schema.get("type")
    if t is not None:
        types = t if isinstance(t, list) else [t]
        if not any(_type_ok(value, x) for x in types):
            got = "null" if value is None else type(value).__name__.replace("str", "string").replace("dict", "object") \
                .replace("list", "array").replace("bool", "boolean").replace("float", "number").replace("int", "integer")
            return out + [f"{w} should be {' or '.join(types)}, not {got}"]
    if "enum" in schema and value not in schema["enum"]:
        out.append(f"{w} is {json.dumps(value)}, not one of {', '.join(json.dumps(e) for e in schema['enum'])}")
    if "const" in schema and value != schema["const"]:
        out.append(f"{w} must be {json.dumps(schema['const'])}")
    if isinstance(value, str):
        if "minLength" in schema and len(value) < schema["minLength"]:
            out.append(f"{w} has {len(value)} characters; at least {schema['minLength']} are needed")
        if "maxLength" in schema and len(value) > schema["maxLength"]:
            out.append(f"{w} has {len(value)} characters; at most {schema['maxLength']} are allowed")
        if "pattern" in schema and not re.search(schema["pattern"], value):
            out.append(f"{w} does not match the pattern {schema['pattern']}")
    if isinstance(value, (int, float)) and not isinstance(value, bool):
        if "minimum" in schema and value < schema["minimum"]:
            out.append(f"{w} is {value}; the least allowed is {schema['minimum']}")
        if "maximum" in schema and value > schema["maximum"]:
            out.append(f"{w} is {value}; the most allowed is {schema['maximum']}")
        if "exclusiveMinimum" in schema and value <= schema["exclusiveMinimum"]:
            out.append(f"{w} is {value}; it must be more than {schema['exclusiveMinimum']}")
        if "exclusiveMaximum" in schema and value >= schema["exclusiveMaximum"]:
            out.append(f"{w} is {value}; it must be less than {schema['exclusiveMaximum']}")
        if schema.get("multipleOf") and (value / schema["multipleOf"]) % 1:
            out.append(f"{w} is {value}; it must be a multiple of {schema['multipleOf']}")
    if isinstance(value, list):
        if "minItems" in schema and len(value) < schema["minItems"]:
            out.append(f"{w} has {len(value)} items; at least {schema['minItems']} are needed")
        if "maxItems" in schema and len(value) > schema["maxItems"]:
            out.append(f"{w} has {len(value)} items; at most {schema['maxItems']} are allowed")
        if schema.get("uniqueItems") and len({json.dumps(v, sort_keys=True) for v in value}) < len(value):
            out.append(f"{w} repeats an item")
        if isinstance(schema.get("items"), dict):
            for i, v in enumerate(value):
                out.extend(validate(v, schema["items"], f"{path}[{i}]" if path else f"item {i}"))
    if isinstance(value, dict):
        props = schema.get("properties") or {}
        for k in schema.get("required") or []:
            if k not in value:
                out.append(f"{f'{path}.{k}' if path else k} is missing")
        extra = schema.get("additionalProperties", True)
        for k, v in value.items():
            p = f"{path}.{k}" if path else k
            if k in props:
                out.extend(validate(v, props[k], p))
            elif extra is False:
                out.append(f"{p} is not a field of {_where(path)}")
            elif isinstance(extra, dict):
                out.extend(validate(v, extra, p))
    return out


# --- one checked single shot ---

class CheckFailed(Exception):
    """The reply broke the rules two times. `rows` are the ledger rows of each
    billed call. `output` is the last reply as parsed. `problems` says why."""

    def __init__(self, problems: list[str], rows: list, output: dict[str, Any] | None):
        super().__init__("; ".join(problems)[:500])
        self.problems, self.rows, self.output = problems, rows, output


@dataclass
class Checked:
    output: dict[str, Any]
    rows: list = field(default_factory=list)
    retried: bool = False
    first_problems: list[str] = field(default_factory=list)


CORRECTIVE = ("\n\nYour previous reply broke these rules:\n{problems}\n"
              "Reply with the whole JSON object again, corrected, and nothing else.")


def complete_checked(choice: Choice, system: str, user: str, schema: dict[str, Any], *,
                     rules: Callable[[dict[str, Any]], list[str]] | None = None, cache_ttl: str | None = None,
                     prepare: Callable[[dict[str, Any]], dict[str, Any]] | None = None,
                     **kwargs: Any) -> Checked:
    """A single shot whose reply is checked here.

    The provider gets its own form of the portable `schema` (for_provider).
    The reply is validated against the full schema, then against
    `rules(output)` (the cross field rules of the role, as sentences). One
    corrective call quotes the errors. `cache_ttl` ("5m" or "1h") caches the
    system prompt on Anthropic. `prepare(output)`, when given, runs on each
    parsed reply before the check (the defaults of the caller for a key that
    a provider can omit, such as a nullable field). Its result is what is
    checked and returned. Other keyword arguments go to oneshot.complete
    (max_tokens, kind, role, deadline, thinking, host). Raises CheckFailed
    after the second miss."""
    from . import oneshot
    bad = problems(schema)
    if bad:
        raise ValueError("the schema is not in the portable form: " + "; ".join(bad))
    rows: list = []

    def once(prompt: str) -> tuple[dict[str, Any], list[str]]:
        try:
            out, got = oneshot.complete(choice, system, prompt, schema=schema, provider_schema=True,
                                        cache_ttl=cache_ttl, **kwargs)
        except oneshot.OneShotError as exc:
            rows.extend(r for r in exc.rows if all(r is not x for x in rows))
            raise
        rows.extend(r for r in got if all(r is not x for x in rows))
        if prepare is not None and isinstance(out, dict):
            out = prepare(out)
        found = validate(out, schema)
        if not found and rules is not None:
            found = list(rules(out))
        return out, found

    out, found = once(user)
    if not found:
        return Checked(out, rows)
    first = found
    try:
        out, found = once(user + CORRECTIVE.format(problems="\n".join(f"- {p}" for p in found)))
    except oneshot.OneShotError as exc:
        exc.rows = rows
        raise
    if found:
        raise CheckFailed(found, rows, out)
    return Checked(out, rows, retried=True, first_problems=first)
