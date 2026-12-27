"""Tools the model may call. They only read: nothing here changes data.

ADK builds each tool's description for the model from the function's name, type hints and
docstring, so those are written for the model.
"""

from collections.abc import Callable
from typing import Any

from donation_agent.api_client import ApiClient, ApiError
from donation_agent.schemas import Category, Size, Species


def tools_for(api: ApiClient) -> list[Callable[..., dict[str, Any]]]:
    """The tools, acting as the owner `api` is logged in as.

    Failures are returned, not raised, so the model can read them and adapt.
    """

    def list_categories() -> dict[str, Any]:
        """List the item categories the app knows, with their slugs."""
        try:
            return {"categories": [c["slug"] for c in api.categories()]}
        except ApiError as err:
            return {"error": str(err)}

    def search_needs(
        category: Category | None = None,
        species: Species | None = None,
        size: Size | None = None,
    ) -> dict[str, Any]:
        """Find what animal associations near the owner are asking for, most urgent first.
        Uses the owner's saved pickup location. Leave out a filter you don't know."""
        filters = {"category": category, "species": species, "size": size}
        try:
            # The coordinates stay here: the model never needs to see them.
            home = api.home()
            needs = api.nearby_needs(home["lat"], home["lng"], limit=10, **filters)
        except ApiError as err:
            return {"error": str(err)}
        return {"needs": needs}

    return [list_categories, search_needs]
