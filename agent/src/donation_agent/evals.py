"""Scores extract() against the examples in evals/examples.jsonl."""

import json
from collections.abc import Callable
from pathlib import Path

from donation_agent.config import AGENT_DIR
from donation_agent.schemas import Extraction

EXAMPLES = AGENT_DIR / "evals" / "examples.jsonl"
FIELDS = ("category", "species", "size", "condition", "quantity")  # titles are free text


def load_examples(path: Path = EXAMPLES) -> list[dict]:
    return [json.loads(line) for line in path.read_text().splitlines() if line.strip()]


def differences(expected: list[dict], actual: list[dict]) -> list[str]:
    """Every way `actual` is wrong. Empty means a pass. Item order doesn't matter."""

    def key(item: dict) -> tuple:
        return tuple(str(item[f]) for f in FIELDS)

    expected, actual = sorted(expected, key=key), sorted(actual, key=key)
    if len(expected) != len(actual):
        return [f"expected {len(expected)} items, got {len(actual)}"]
    return [
        f"{want['category']}.{field}: expected {want[field]!r}, got {got[field]!r}"
        for want, got in zip(expected, actual, strict=True)
        for field in FIELDS
        if want[field] != got[field]
    ]


def run(extract: Callable[[str], Extraction]) -> bool:
    examples = load_examples()
    passed = 0
    for example in examples:
        actual = [item.model_dump() for item in extract(example["message"]).items]
        problems = differences(example["items"], actual)
        passed += not problems
        print("PASS" if not problems else "FAIL", example["message"])
        for problem in problems:
            print("    ", problem)
    print(f"\n{passed}/{len(examples)} passed")
    return passed == len(examples)
