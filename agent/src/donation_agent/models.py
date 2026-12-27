"""The model. The rest of the code takes any ADK model (a BaseLlm), so tests can pass a fake."""

import os

from google.adk.models.base_llm import BaseLlm
from google.adk.models.google_llm import Gemini

KEY_VARIABLES = ("GOOGLE_API_KEY", "GEMINI_API_KEY")


def gemini(name: str) -> BaseLlm:
    """A Gemini model. It reads GOOGLE_API_KEY, or GEMINI_API_KEY, from the environment
    when it makes its first call. `name` comes from MODEL, which has no default."""
    if not name:
        raise SystemExit("No model: set MODEL in agent/.env, for example MODEL=gemini-4-hydrogen.")
    return Gemini(model=name)


def has_key() -> bool:
    """Whether a Gemini API key is set up. The model only finds out at its first call."""
    return any(os.getenv(name) for name in KEY_VARIABLES)
