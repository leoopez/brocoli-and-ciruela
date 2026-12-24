"""Client for the Go API. The agent acts as the logged-in user, never more."""

from typing import Any

import httpx

from donation_agent import telemetry

USER_AGENT = "donation-agent/0.1"


class ApiError(Exception):
    """An error answer from the API. `code` is stable; see docs/api.md."""

    def __init__(self, status: int, code: str, message: str):
        super().__init__(f"{code}: {message}")
        self.status = status
        self.code = code
        self.message = message


class ApiClient:
    def __init__(
        self,
        base_url: str,
        token: str | None = None,
        transport: httpx.BaseTransport | None = None,
    ):
        self._http = httpx.Client(base_url=base_url, timeout=10, transport=transport)
        self.token = token

    def _call(self, method: str, path: str, **kwargs: Any) -> Any:
        """One request, in a span of its own that the Go API continues. An error
        answer is logged with its status, not as a failed span: it's an answer."""
        with telemetry.span(
            "go_api",
            method=method,
            path=path,
            params=telemetry.payload(kwargs.get("params")),
            request_body=telemetry.payload(kwargs.get("json")),
        ) as attrs:
            current = telemetry.current_span()
            assert current is not None
            headers = {"User-Agent": USER_AGENT, telemetry.HEADER: current.traceparent()}
            if self.token:
                headers["Authorization"] = f"Bearer {self.token}"
            try:
                res = self._http.request(method, path, headers=headers, **kwargs)
            except httpx.TransportError as err:
                raise ApiError(0, "unreachable", f"cannot reach the API: {err}") from err
            try:
                body = res.json()
            except ValueError:
                body = None
            attrs["http_status"] = res.status_code
            attrs["response_body"] = telemetry.payload(body)
        return self._answer(res, body)

    @staticmethod
    def _answer(res: httpx.Response, body: Any) -> Any:
        if res.is_error:
            error = body.get("error", {}) if isinstance(body, dict) else {}
            raise ApiError(
                res.status_code, error.get("code", "http_error"), error.get("message", res.text)
            )
        return body

    def ready(self) -> None:
        self._call("GET", "/readyz")

    def me(self) -> dict:
        return self._call("GET", "/v1/me")["user"]

    def login(self, email: str, password: str) -> None:
        body = {"email": email, "password": password}
        self.token = self._call("POST", "/v1/auth/login", json=body)["token"]

    def signup(self, email: str, password: str, display_name: str) -> None:
        body = {"email": email, "password": password, "display_name": display_name}
        self.token = self._call("POST", "/v1/auth/signup", json=body)["token"]

    def categories(self) -> list[dict]:
        return self._call("GET", "/v1/categories")["data"]

    def locations(self) -> list[dict]:
        return self._call("GET", "/v1/locations")["data"]

    def home(self) -> dict:
        """The owner's default pickup location."""
        locations = self.locations()  # default first
        if not locations:
            raise ApiError(0, "no_location", "the owner has no pickup location yet")
        return locations[0]

    def create_location(self, **location: Any) -> dict:
        return self._call("POST", "/v1/locations", json=location)

    def nearby_needs(self, lat: float, lng: float, **filters: Any) -> list[dict]:
        params = {"lat": lat, "lng": lng} | {k: v for k, v in filters.items() if v is not None}
        return self._call("GET", "/v1/needs/nearby", params=params)["data"]

    # These two change data. Call them only after the owner has approved.

    def create_item(self, **item: Any) -> dict:
        return self._call("POST", "/v1/items", json=item)

    def propose_match(self, item_id: str, need_id: str) -> dict:
        return self._call("POST", "/v1/matches", json={"item_id": item_id, "need_id": need_id})
