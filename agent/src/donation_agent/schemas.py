"""What the model extracts from an owner's message.

The allowed values mirror the Go API: categories from db/seed.sql, the rest
from the enums in db/migrations/001_init.sql.
"""

from typing import Literal

from pydantic import BaseModel, Field

Category = Literal[
    "collars", "leashes", "harnesses", "beds", "bowls", "toys",
    "carriers", "crates", "clothing", "grooming", "litter", "other",
]  # fmt: skip
Species = Literal["dog", "cat", "bird", "small_mammal", "reptile", "fish", "other", "any"]
Size = Literal["xs", "s", "m", "l", "xl", "one_size"]
Condition = Literal["new", "like_new", "good", "fair"]


class ExtractedItem(BaseModel):
    """One kind of item. None means the owner did not say, so we can ask."""

    category: Category
    title: str = Field(description="Short listing title, such as 'Medium dog bed'")
    species: Species | None = Field(description="Animal it is for, or null if not stated")
    size: Size | None = Field(description="Size, or null if not stated")
    condition: Condition | None = Field(description="Condition, or null if not stated")
    quantity: int = Field(description="How many, 1 if not stated")


class Extraction(BaseModel):
    items: list[ExtractedItem] = Field(description="Empty if nothing is being given away")
