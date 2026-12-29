import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it } from "vitest";
import { session } from "../api/session";
import type {
  NearbyAssociation,
  NearbyMember,
  PickupLocation,
} from "../api/types";
import { mockApi, renderApp, sampleUser } from "../test/utils";

const ok =
  (body: unknown, status = 200) =>
  () => ({ status, body });
const list = (data: unknown[]) => ok({ data });
const member = { "GET /v1/me": ok({ user: sampleUser }) };

function sent(fetchMock: ReturnType<typeof mockApi>, key: string) {
  return fetchMock.mock.calls
    .filter(
      ([url, init]) =>
        `${init?.method ?? "GET"} ${String(url).split("?")[0]}` === key,
    )
    .map(([url, init]) => ({
      url: String(url),
      body: init?.body ? JSON.parse(String(init.body)) : undefined,
    }));
}

beforeEach(() => {
  session.setToken("bcs_stored");
  Object.defineProperty(navigator, "geolocation", {
    configurable: true,
    value: {
      getCurrentPosition: (ok: PositionCallback) =>
        ok({
          coords: { latitude: 19.4, longitude: -99.1 },
        } as GeolocationPosition),
    },
  });
});

const person = (over: Partial<NearbyMember>): NearbyMember => ({
  user_id: 'u2', display_name: 'Ben', city: 'CDMX', distance_km: 2, mutual_friends: 0, status: null, ...over,
}); // prettier-ignore

const home: PickupLocation = {
  id: 'l1', label: 'Casa', city: 'CDMX', postal_code: null, lat: 19.42, lng: -99.16, is_default: true,
}; // prettier-ignore

describe("network", () => {
  it("finds people nearby and connects with them", async () => {
    let people = [
      person({}),
      person({
        user_id: "u3",
        display_name: "Cy",
        distance_km: 4,
        mutual_friends: 2,
        status: "incoming",
      }),
      person({
        user_id: "u4",
        display_name: "Dee",
        city: null,
        distance_km: 9,
        status: "friends",
      }),
    ];
    const fetchMock = mockApi({
      ...member,
      "GET /v1/locations": list([]),
      "GET /v1/people/nearby": () => ({ status: 200, body: { data: people } }),
      "POST /v1/friends": () => {
        people = people.map((p) =>
          p.user_id === "u2" ? { ...p, status: "outgoing" as const } : p,
        );
        return {
          status: 201,
          body: {
            user_id: "u2",
            display_name: "Ben",
            status: "outgoing",
            since: "2026-12-28T10:00:00Z",
          },
        };
      },
      "POST /v1/friends/u3/accept": () => {
        people = people.map((p) =>
          p.user_id === "u3" ? { ...p, status: "friends" as const } : p,
        );
        return { status: 200, body: {} };
      },
    });
    renderApp("/network");

    expect(
      await screen.findByRole("tab", { name: "People", selected: true }),
    ).toBeInTheDocument();
    await userEvent.click(
      screen.getByRole("button", { name: "Use my location" }),
    );

    const found = await screen.findByRole("list", { name: "People nearby" });
    expect(within(found).getAllByRole("listitem")).toHaveLength(3);
    expect(found).toHaveTextContent("CDMX · about 2 km away");
    expect(found).toHaveTextContent("2 mutual friends");
    expect(within(found).getByText("Friends")).toBeInTheDocument();

    await userEvent.click(
      screen.getByRole("button", { name: "Connect with Ben" }),
    );
    expect(await screen.findByText("Request sent")).toBeInTheDocument();
    expect(sent(fetchMock, "POST /v1/friends").map((c) => c.body)).toEqual([
      { user_id: "u2" },
    ]);

    await userEvent.click(screen.getByRole("button", { name: "Accept Cy" }));
    expect(await within(found).findAllByText("Friends")).toHaveLength(2);

    const search = sent(fetchMock, "GET /v1/people/nearby")[0].url;
    expect(search).toContain("lat=19.4");
    expect(search).toContain("radius_m=15000");
  });

  it("searches by name from the saved address", async () => {
    const fetchMock = mockApi({
      ...member,
      'GET /v1/locations': list([home]),
      'GET /v1/people/nearby': ({ url }) =>
        ({ status: 200, body: { data: url.includes('q=zz') ? [] : [person({})] } }),
    }); // prettier-ignore
    renderApp("/network");

    await userEvent.click(
      await screen.findByRole("button", { name: "Use my address (Casa)" }),
    );
    expect(await screen.findByText("Ben")).toBeInTheDocument();
    expect(
      screen.getByText(/Near your address “Casa”, CDMX/),
    ).toBeInTheDocument();

    await userEvent.type(screen.getByLabelText("Search by name"), "zz");
    expect(
      await screen.findByText(/No one called “zz” nearby/),
    ).toBeInTheDocument();
    expect(sent(fetchMock, "GET /v1/people/nearby").at(-1)?.url).toContain(
      "lat=19.42",
    );
  });

  it("lets a member choose to be found", async () => {
    const fetchMock = mockApi({
      ...member,
      "GET /v1/locations": list([]),
      "PUT /v1/me/discoverable": ok({
        user: { ...sampleUser, discoverable: true },
      }),
    });
    renderApp("/network");

    const toggle = await screen.findByRole("checkbox", {
      name: /Let members near me find me/,
    });
    expect(toggle).not.toBeChecked();
    await userEvent.click(toggle);
    expect(
      await screen.findByRole("checkbox", {
        name: /Let members near me find me/,
      }),
    ).toBeChecked();
    expect(
      sent(fetchMock, "PUT /v1/me/discoverable").map((c) => c.body),
    ).toEqual([{ discoverable: true }]);
  });

  it("shows associations nearby on their own tab, with a wider radius", async () => {
    const patitas: NearbyAssociation = {
      id: 'a1', name: 'Patitas Unidas', city: 'CDMX', country: 'MX', lat: 19.41, lng: -99.17,
      distance_m: 3400, open_needs: 1,
    }; // prettier-ignore
    const fetchMock = mockApi({
      ...member,
      "GET /v1/locations": list([]),
      "GET /v1/associations/nearby": list([patitas]),
      "GET /v1/gold-memberships": list([]),
    });
    const { router } = renderApp("/network");

    await userEvent.click(
      await screen.findByRole("tab", { name: "Associations" }),
    );
    expect(router.state.location.search).toBe("?tab=associations");
    await userEvent.selectOptions(
      screen.getByRole("combobox", { name: /Within/ }),
      "50 km",
    );
    await userEvent.click(
      screen.getByRole("button", { name: "Use my location" }),
    );

    const found = await screen.findByRole("list", {
      name: "Associations nearby",
    });
    expect(found).toHaveTextContent("Patitas Unidas");
    expect(found).toHaveTextContent("1 open request");
    expect(
      await screen.findByRole("button", {
        name: "Become a gold member of Patitas Unidas",
      }),
    ).toBeInTheDocument();
    expect(sent(fetchMock, "GET /v1/associations/nearby")[0].url).toContain(
      "radius_m=50000",
    );
  });

  it("is in the menu for members", async () => {
    mockApi({ ...member, "GET /v1/locations": list([]) });
    renderApp("/network");
    expect(
      await screen.findByRole("link", { name: "Network" }),
    ).toHaveAttribute("href", "/network");
  });
});
