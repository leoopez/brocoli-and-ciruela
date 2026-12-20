"""Tools the model may call. They only read: nothing here changes data."""

import json
from typing import Any, get_args

from donation_agent.api_client import ApiClient, ApiError
from donation_agent.schemas import Category, Size, Species

TOOLS: list[dict[str, Any]] = [
    {
        "name": "list_categories",
        "description": "List the item categories the app knows, with their slugs.",
        "input_schema": {"type": "object", "properties": {}, "additionalProperties": False},
    },
    {
        "name": "search_needs",
        "description": (
            "Find what animal refuges near the owner are asking for, most urgent first. "
            "Uses the owner's saved pickup location. Leave out a filter you don't know."
        ),
        "input_schema": {
            "type": "object",
            "properties": {
                "category": {"type": "string", "enum": list(get_args(Category))},
                "species": {"type": "string", "enum": list(get_args(Species))},
                "size": {"type": "string", "enum": list(get_args(Size))},
            },
            "additionalProperties": False,
        },
    },
]


def run_tool(api: ApiClient, name: str, args: dict[str, Any]) -> tuple[str, bool]:
    """Run one tool call. Returns (text for the model, whether it failed).

    Failures are returned, not raised, so the model can read them and adapt.
    """
    try:
        if name == "list_categories":
            return json.dumps([c["slug"] for c in api.categories()]), False
        if name == "search_needs":
            return _search_needs(api, args)
    except ApiError as err:
        return str(err), True
    return f"unknown tool: {name}", True


def _search_needs(api: ApiClient, args: dict[str, Any]) -> tuple[str, bool]:
    unknown = set(args) - {"category", "species", "size"}
    if unknown:
        return f"unknown arguments: {', '.join(sorted(unknown))}", True
    # The coordinates stay here: the model never needs to see them.
    home = api.home()
    return json.dumps(api.nearby_needs(home["lat"], home["lng"], limit=10, **args)), False
