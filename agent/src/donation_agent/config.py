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
    log_level: str = "INFO"
    # Log payloads (secrets removed) up to log_payload_max_bytes each.
    log_payloads: bool = True
    log_payload_max_bytes: int = 4096


def load_settings() -> Settings:
    # Real environment variables win over the file. The Gemini model reads
    # GOOGLE_API_KEY from the environment, so it can live in the file too.
    # MODEL has no default: it comes from the environment or agent/.env.
    load_dotenv(AGENT_DIR / ".env")
    return Settings(
        model=os.getenv("MODEL", "").strip(),
        api_url=os.getenv("API_URL", "http://localhost:8080"),
        dev_email=os.getenv("DEV_EMAIL", "agent-dev@example.com"),
        dev_password=os.getenv("DEV_PASSWORD", "practice-only"),
        log_level=os.getenv("LOG_LEVEL", "INFO"),
        log_payloads=os.getenv("LOG_PAYLOADS", "true").strip().lower() in ("1", "true", "yes"),
        log_payload_max_bytes=int(os.getenv("LOG_PAYLOAD_MAX_BYTES", "4096")),
    )
