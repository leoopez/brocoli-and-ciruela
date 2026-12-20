"""Settings from the environment, or from agent/.env when it exists."""

import os
from dataclasses import dataclass
from pathlib import Path

from dotenv import load_dotenv

AGENT_DIR = Path(__file__).resolve().parents[2]


@dataclass(frozen=True)
class Settings:
    model: str
    api_url: str
    dev_email: str
    dev_password: str


def load_settings() -> Settings:
    # Real environment variables win over the file. The Anthropic SDK reads
    # its own credentials from the environment, so they can live there too.
    load_dotenv(AGENT_DIR / ".env")
    return Settings(
        model=os.getenv("MODEL", "claude-opus-5-5"),
        api_url=os.getenv("API_URL", "http://localhost:8080"),
        dev_email=os.getenv("DEV_EMAIL", "agent-dev@example.com"),
        dev_password=os.getenv("DEV_PASSWORD", "practice-only"),
    )
