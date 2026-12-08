"""The agent registry: one YAML file for each role, under agents/.

The prompt of a role is the shared protocol plus the role file. Its version is
the file version plus a hash of the prompt and the schema. A prompt change
without a version increase fails the self check."""
from __future__ import annotations

import hashlib
import os
from dataclasses import dataclass, field
from pathlib import Path

import yaml

from .host import current

ROOT = Path(os.environ.get("WORKER_APP_ROOT", "/app"))


@dataclass(frozen=True)
class AgentSpec:
    name: str
    version: int
    role: str
    runner: str                 # agentic | single_shot
    task_class: str
    prompt_file: str
    components: tuple[str, ...]
    tools: tuple[str, ...]
    output_schema: str
    max_turns: int
    budget_share: float
    wall_seconds: int
    prompt_hash: str = ""
    agent_version: str = ""
    schema_hash: str = ""      # The JSON of the output schema, for the version lock.
    # Kinds of data that the role needs. The chain of the subject must supply
    # one of them (worker.data.capability). Empty means none.
    data_needs: tuple[str, ...] = ()
    # crypto (the default) or equity: the bundle of the role.
    market: str = "crypto"
    system_prompt: str = field(default="", repr=False)


def _load_one(path: Path) -> AgentSpec:
    raw = yaml.safe_load(path.read_text())
    prompt_path = ROOT / raw["prompt_file"]
    role_text = prompt_path.read_text()
    # An agentic role reads the protocol of its market (protocol_file). The default is the crypto protocol.
    protocol = (ROOT / raw.get("protocol_file", "prompts/protocol.md")).read_text() if raw.get("runner") == "agentic" else ""
    system = (protocol + "\n\n" + role_text).strip() if protocol else role_text
    schemas = current().need("schemas")
    schema_name = raw["output_schema"]
    if schema_name not in schemas.SCHEMAS:
        raise ValueError(f"{path.name}: unknown output_schema {schema_name}")
    digest = hashlib.sha256((system + schema_name).encode()).hexdigest()[:8]
    import json as _json
    schema_digest = hashlib.sha256(_json.dumps(schemas.json_schema(schema_name), sort_keys=True).encode()).hexdigest()[:8]
    name = raw["name"]
    return AgentSpec(
        name=name, version=int(raw["version"]), role=raw["role"], runner=raw["runner"],
        task_class=raw["task_class"], prompt_file=raw["prompt_file"],
        components=tuple(raw.get("components", [])), tools=tuple(raw.get("tools", [])),
        output_schema=schema_name, max_turns=int(raw.get("max_turns", 20)),
        budget_share=float(raw.get("budget_share", 0.1)), wall_seconds=int(raw.get("wall_seconds", 600)),
        prompt_hash=digest, agent_version=f"{name}-v{raw['version']}+{digest}", system_prompt=system,
        schema_hash=schema_digest, data_needs=tuple(raw.get("data_needs", [])), market=str(raw.get("market") or "crypto"),
    )


def load_registry(directory: Path | None = None, *, overrides: bool = True) -> dict[str, AgentSpec]:
    """Each agent file. The share and limits of each researcher from the
    operator (the research_team setting) apply, unless overrides is False."""
    from dataclasses import replace

    live = current().need("live") if overrides else None
    directory = directory or ROOT / "agents"
    registry: dict[str, AgentSpec] = {}
    for path in sorted(directory.glob("*.yaml")):
        spec = _load_one(path)
        if overrides:
            share, turns, wall = live.agent_limits(spec.name, spec.budget_share, spec.max_turns, spec.wall_seconds)
            spec = replace(spec, budget_share=share, max_turns=turns, wall_seconds=wall)
        registry[spec.name] = spec
    return registry


# The roles that run, and their order. The four researchers fan out. The
# Contrarian waits for all of them. Synthesis runs last.
RESEARCHERS = ("project", "social", "narrative", "onchain")
# The bundle of a stock: four equity researchers, technicals calculated in
# code, and its own Contrarian and Synthesis.
EQUITY_RESEARCHERS = ("business", "fundamentals", "ownership", "news")
ALL_RESEARCHERS = RESEARCHERS + EQUITY_RESEARCHERS


def market_of(subject: dict | None) -> str:
    """equity for a stock, crypto for everything else."""
    return "equity" if str((subject or {}).get("kind") or "").lower() == "stock" else "crypto"


@dataclass(frozen=True)
class Team:
    """The roles of a team: the researchers that fan out, the role that waits
    for all of them (contrarian) and the role that runs last (synthesis). An
    app with a different team gives its own. RESEARCH_TEAMS is the default
    pair."""
    researchers: tuple[str, ...]
    contrarian: str
    synthesis: str

    def roles(self) -> tuple[str, ...]:
        return (*self.researchers, self.contrarian, self.synthesis)


RESEARCH_TEAMS: dict[str, Team] = {
    "crypto": Team(RESEARCHERS, "contrarian", "synthesis"),
    "equity": Team(EQUITY_RESEARCHERS, "contrarian_equity", "synthesis_equity"),
}


def bundle_roles(market: str, teams: dict[str, Team] | None = None) -> tuple[tuple[str, ...], str, str]:
    """(researchers, contrarian, synthesis) of the bundle of a market, from
    the teams of the app (RESEARCH_TEAMS when none are given). A market that
    the teams do not name uses the first team."""
    teams = teams or RESEARCH_TEAMS
    t = teams.get(market) or next(iter(teams.values()))
    return t.researchers, t.contrarian, t.synthesis


# The prompt version lock: worker/agents/versions.lock.json pins, for each
# agent, the version and the prompt and schema hash of its release. The self
# check (and the test suite) refuses a prompt or schema change with the same
# version. Otherwise the eval and the runs table have two different prompts
# under one version.
LOCK_NAME = "versions.lock.json"


def lock_path(directory: Path | None = None) -> Path:
    return (directory or ROOT / "agents") / LOCK_NAME


def read_lock(directory: Path | None = None) -> dict:
    import json
    path = lock_path(directory)
    if not path.exists():
        return {}
    return json.loads(path.read_text()).get("agents", {})


def check_versions(registry: dict[str, AgentSpec] | None = None, lock: dict | None = None,
                   directory: Path | None = None) -> list[str]:
    """Problems between the registry and the lock, as sentences. Empty when
    they agree. The important problem is a changed hash under the same
    version. A version increase, a new agent or a removed agent needs a new
    lock: `python -m worker.agents --write-lock`."""
    registry = registry if registry is not None else load_registry(directory, overrides=False)
    lock = lock if lock is not None else read_lock(directory)
    problems: list[str] = []
    for name, spec in sorted(registry.items()):
        pinned = lock.get(name)
        if pinned is None:
            problems.append(f"{name}: not in {LOCK_NAME}; run python -m worker.agents --write-lock")
            continue
        pv, ph, sh = int(pinned.get("version", 0)), str(pinned.get("prompt_hash", "")), str(pinned.get("schema_hash", ""))
        if spec.version == pv and spec.prompt_hash != ph:
            problems.append(f"{name}: the prompt changed ({ph} to {spec.prompt_hash}) without a version bump "
                            f"(still v{pv}); bump version in agents/{name}.yaml")
        elif spec.version == pv and sh and spec.schema_hash != sh:
            problems.append(f"{name}: the output schema {spec.output_schema} changed ({sh} to {spec.schema_hash}) without a "
                            f"version bump (still v{pv}); bump version in agents/{name}.yaml")
        elif spec.version < pv:
            problems.append(f"{name}: version went back from v{pv} to v{spec.version}")
        elif spec.version > pv:
            problems.append(f"{name}: bumped to v{spec.version}; run python -m worker.agents --write-lock")
    for name in sorted(set(lock) - set(registry)):
        problems.append(f"{name}: in {LOCK_NAME} but no agent file; run python -m worker.agents --write-lock")
    return problems


def write_lock(directory: Path | None = None) -> list[str]:
    """Writes the lock again from the registry. If a prompt changed without
    a version increase, it writes nothing and returns the problems."""
    import json
    registry = load_registry(directory, overrides=False)
    lock = read_lock(directory)
    bad = [p for p in check_versions(registry, lock, directory) if "without a version bump" in p or "went back" in p]
    if bad:
        return bad
    body = {"_note": "Written by python -m worker.agents --write-lock. A prompt or schema change needs a version bump "
                     "in the agent file first; the self check fails otherwise.",
            "agents": {n: {"version": s.version, "prompt_hash": s.prompt_hash, "schema_hash": s.schema_hash}
                       for n, s in sorted(registry.items())}}
    lock_path(directory).write_text(json.dumps(body, indent=2) + "\n")
    return []


if __name__ == "__main__":
    import sys
    if "--write-lock" in sys.argv:
        problems = write_lock()
        for p in problems:
            print(p)
        sys.exit(1 if problems else 0)
    problems = check_versions()
    for p in problems:
        print(p)
    print("agent versions match the lock" if not problems else f"{len(problems)} problem(s)")
    sys.exit(1 if problems else 0)
