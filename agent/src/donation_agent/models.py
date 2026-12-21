"""The chat model. The rest of the code takes any LangChain chat model."""

from langchain_core.language_models import BaseChatModel
from langchain_google_genai import ChatGoogleGenerativeAI


def chat_model(name: str) -> BaseChatModel:
    """A Gemini model. It reads GOOGLE_API_KEY, or GEMINI_API_KEY, from the environment."""
    return ChatGoogleGenerativeAI(model=name)
