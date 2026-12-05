"""The prompt version lock: a prompt or schema change without a version
bump fails the self check, and this suite on the repository itself."""
from __future__ import annotations

import shutil
from pathlib import Path

from worker.agents import check_versions, load_registry, read_lock, write_lock

APP = Path(__file__).resolve().parents[1]


def test_repository_agents_match_the_lock():
    assert check_versions() == [], "a prompt changed without a version bump, or the lock is stale"


def _copy_app(tmp_path: Path) -> Path:
    for d in ("agents", "prompts"):
        shutil.copytree(APP / d, tmp_path / d)
    return tmp_path


def _registry(root: Path):
    import worker.agents as agents
    old = agents.ROOT
    agents.ROOT = root
    try:
        return load_registry(root / "agents", overrides=False)
    finally:
        agents.ROOT = old


def test_prompt_edit_without_bump_fails(tmp_path):
    root = _copy_app(tmp_path)
    role = root / "prompts" / "roles" / "synthesis.txt"
    role.write_text(role.read_text() + "\nOne more instruction.\n")
    problems = check_versions(_registry(root), read_lock(root / "agents"))
    assert len(problems) == 1 and "synthesis" in problems[0] and "without a version bump" in problems[0]


def test_bump_then_write_lock_passes(tmp_path):
    import worker.agents as agents
    root = _copy_app(tmp_path)
    role = root / "prompts" / "roles" / "synthesis.txt"
    role.write_text(role.read_text() + "\nOne more instruction.\n")
    yaml_path = root / "agents" / "synthesis.yaml"
    text = yaml_path.read_text()
    version = int(next(line.split(":")[1] for line in text.splitlines() if line.startswith("version:")))
    yaml_path.write_text(text.replace(f"version: {version}", f"version: {version + 1}"))
    problems = check_versions(_registry(root), read_lock(root / "agents"))
    assert len(problems) == 1 and "bumped" in problems[0]
    old = agents.ROOT
    agents.ROOT = root
    try:
        assert write_lock(root / "agents") == []
        assert check_versions(directory=root / "agents") == []
    finally:
        agents.ROOT = old


def test_write_lock_refuses_an_unbumped_change(tmp_path):
    import worker.agents as agents
    root = _copy_app(tmp_path)
    before = (root / "agents" / "versions.lock.json").read_text()
    role = root / "prompts" / "scout.txt"
    role.write_text(role.read_text() + "\nchanged\n")
    old = agents.ROOT
    agents.ROOT = root
    try:
        problems = write_lock(root / "agents")
    finally:
        agents.ROOT = old
    assert problems and "scout" in problems[0]
    assert (root / "agents" / "versions.lock.json").read_text() == before
