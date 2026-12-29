import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState, type KeyboardEvent } from "react";
import { Link, useSearchParams } from "react-router";
import {
  catalogApi,
  donationsApi,
  friendsApi,
  peopleApi,
} from "../api/endpoints";
import type { NearbyMember, PickupLocation } from "../api/types";
import { useAuth } from "../auth/context";
import { FormError } from "../components/FormError";
import { GoldApply } from "../components/GoldMembership";
import { formatDistance } from "../lib/format";
import { locateMe, type Position } from "../lib/geolocation";

const tabs = [
  { id: "people", label: "People" },
  { id: "associations", label: "Associations" },
] as const;
type Tab = (typeof tabs)[number]["id"];

const radii = [5_000, 15_000, 50_000] as const;

/**
 * A member's local network: other members who chose to be found, and
 * verified associations, around them. Connect with people as friends, and
 * back associations as a gold member.
 */
export function NetworkPage() {
  const [params, setParams] = useSearchParams();
  const tab: Tab =
    params.get("tab") === "associations" ? "associations" : "people";
  const [at, setAt] = useState<Position | null>(null);
  const [radiusM, setRadiusM] = useState<number>(15_000);

  const select = (next: Tab) =>
    setParams(next === "people" ? {} : { tab: next }, { replace: true });

  // Arrow keys move between tabs, as screen reader users expect of a tablist.
  function onTabKey(e: KeyboardEvent) {
    if (e.key !== "ArrowRight" && e.key !== "ArrowLeft") return;
    const i = tabs.findIndex((t) => t.id === tab);
    const next =
      tabs[(i + (e.key === "ArrowRight" ? 1 : tabs.length - 1)) % tabs.length]
        .id;
    select(next);
    document.getElementById(`network-tab-${next}`)?.focus();
  }

  return (
    <section className="card wide">
      <h1>Network</h1>
      <p className="muted">
        Meet members who give pet gear near you, and the associations they give
        to. Connect with people as friends, and back associations as a gold
        member.
      </p>

      <SearchFrom
        at={at}
        onReady={setAt}
        radiusM={radiusM}
        onRadius={setRadiusM}
      />

      <div
        className="tabs"
        role="tablist"
        aria-label="Network"
        onKeyDown={onTabKey}
      >
        {tabs.map((t) => (
          <button
            key={t.id}
            id={`network-tab-${t.id}`}
            type="button"
            role="tab"
            className="tab"
            aria-selected={tab === t.id}
            aria-controls={`network-panel-${t.id}`}
            tabIndex={tab === t.id ? 0 : -1}
            onClick={() => select(t.id)}
          >
            {t.label}
          </button>
        ))}
      </div>
      <div
        id={`network-panel-${tab}`}
        role="tabpanel"
        aria-labelledby={`network-tab-${tab}`}
      >
        {tab === "people" ? (
          <People at={at} radiusM={radiusM} />
        ) : (
          <Associations at={at} radiusM={radiusM} />
        )}
      </div>
    </section>
  );
}

/** Where to search from: the browser's location, or the member's default address. */
function SearchFrom({
  at,
  onReady,
  radiusM,
  onRadius,
}: {
  at: Position | null;
  onReady: (at: Position) => void;
  radiusM: number;
  onRadius: (m: number) => void;
}) {
  const [state, setState] = useState<"idle" | "locating" | { error: string }>(
    "idle",
  );
  const [from, setFrom] = useState<PickupLocation | null>(null);
  const locations = useQuery({
    queryKey: ["locations"],
    queryFn: ({ signal }) => donationsApi.locations(signal),
  });
  const saved =
    locations.data?.find((l) => l.is_default) ?? locations.data?.[0];

  const searchFromAddress = (address: PickupLocation) => {
    setFrom(address);
    onReady({ lat: address.lat, lng: address.lng });
  };

  function findMe() {
    setState("locating");
    locateMe().then(
      (pos) => {
        setState("idle");
        setFrom(null);
        onReady(pos);
      },
      (err: Error) => setState({ error: err.message }),
    );
  }

  return (
    <div className="form">
      <div className="actions">
        <button
          type="button"
          className="button"
          onClick={findMe}
          disabled={state === "locating"}
        >
          {state === "locating"
            ? "Finding you…"
            : at && !from
              ? "Update my location"
              : "Use my location"}
        </button>
        {saved && (
          <button
            type="button"
            className="button button-secondary"
            onClick={() => searchFromAddress(saved)}
          >
            Use my address ({saved.label})
          </button>
        )}
        <label className="hint">
          Within{" "}
          <select
            value={radiusM}
            onChange={(e) => onRadius(Number(e.target.value))}
          >
            {radii.map((m) => (
              <option key={m} value={m}>
                {m / 1000} km
              </option>
            ))}
          </select>
        </label>
      </div>
      {typeof state === "object" && (
        <p className="form-error" role="alert">
          {state.error}{" "}
          {!saved && (
            <>
              Or <Link to="/account">add a default address</Link> to search
              from.
            </>
          )}
        </p>
      )}
      {from && (
        <p className="muted">
          Near your address “{from.label}”{from.city && `, ${from.city}`}.
        </p>
      )}
      {!at && (
        <p className="muted">
          We use your location only to search. It is not saved or shown to
          anyone.
        </p>
      )}
    </div>
  );
}

function useDebounced<T>(value: T, ms: number): T {
  const [debounced, setDebounced] = useState(value);
  useEffect(() => {
    const id = setTimeout(() => setDebounced(value), ms);
    return () => clearTimeout(id);
  }, [value, ms]);
  return debounced;
}

const peopleKey = ["people", "nearby"] as const;

function People({ at, radiusM }: { at: Position | null; radiusM: number }) {
  const [name, setName] = useState("");
  const query = useDebounced(name.trim(), 300);
  const people = useQuery({
    queryKey: [...peopleKey, at, radiusM, query],
    queryFn: ({ signal }) =>
      peopleApi.nearby({ ...at!, radiusM, name: query }, signal),
    enabled: at !== null,
  });

  return (
    <>
      <Discoverable />
      <div className="form field">
        <label htmlFor="people-name">Search by name</label>
        <input
          id="people-name"
          type="search"
          maxLength={80}
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="Anyone nearby"
        />
      </div>
      {!at && (
        <p className="muted">
          Choose where to search from to see people near you.
        </p>
      )}
      {at && people.isPending && <p className="muted">Searching…</p>}
      <FormError error={people.error} />
      {people.data?.length === 0 && (
        <p>
          {query
            ? `No one called “${query}” nearby.`
            : "No one nearby has made themselves visible yet."}{" "}
          Invite friends by email on the <Link to="/friends">Friends</Link>{" "}
          page.
        </p>
      )}
      {people.data && people.data.length > 0 && (
        <ul className="item-list" aria-label="People nearby">
          {people.data.map((p) => (
            <PersonRow key={p.user_id} person={p} />
          ))}
        </ul>
      )}
    </>
  );
}

/** The member's own choice to show up in others' search. */
function Discoverable() {
  const { user, updateUser } = useAuth();
  const queryClient = useQueryClient();
  const set = useMutation({
    mutationFn: peopleApi.setDiscoverable,
    onSuccess: async (updated) => {
      updateUser(updated);
      await queryClient.invalidateQueries({ queryKey: peopleKey });
    },
  });
  const on = set.isPending
    ? (set.variables ?? false)
    : (user?.discoverable ?? false);

  return (
    <div className="form">
      <label className="toggle">
        <input
          type="checkbox"
          checked={on}
          disabled={set.isPending}
          onChange={(e) => set.mutate(e.target.checked)}
        />
        <span>
          Let members near me find me
          <span className="hint">
            They see your name, your city and roughly how far away you are,
            never your address or email.
          </span>
        </span>
      </label>
      <FormError error={set.error} />
    </div>
  );
}

const plural = (n: number, one: string, many: string) =>
  n === 1 ? `1 ${one}` : `${n} ${many}`;

function PersonRow({ person: p }: { person: NearbyMember }) {
  const queryClient = useQueryClient();
  const refresh = () =>
    Promise.all([
      queryClient.invalidateQueries({ queryKey: peopleKey }),
      queryClient.invalidateQueries({ queryKey: ["friends"] }),
    ]);
  const connect = useMutation({
    mutationFn: () => friendsApi.addById(p.user_id),
    onSuccess: refresh,
  });
  const accept = useMutation({
    mutationFn: () => friendsApi.accept(p.user_id),
    onSuccess: refresh,
  });
  const busy = connect.isPending || accept.isPending;

  return (
    <li>
      <div className="item-info">
        <strong>{p.display_name}</strong>
        <div className="muted">
          {[p.city, `about ${p.distance_km} km away`]
            .filter(Boolean)
            .join(" · ")}
          {p.mutual_friends > 0 &&
            ` · ${plural(p.mutual_friends, "mutual friend", "mutual friends")}`}
        </div>
        <FormError error={connect.error ?? accept.error} />
      </div>
      <div className="actions">
        {p.status === null && (
          <button
            type="button"
            className="button button-small"
            disabled={busy}
            onClick={() => connect.mutate()}
            aria-label={`Connect with ${p.display_name}`}
          >
            {connect.isPending ? "Sending…" : "Connect"}
          </button>
        )}
        {p.status === "incoming" && (
          <button
            type="button"
            className="button button-small"
            disabled={busy}
            onClick={() => accept.mutate()}
            aria-label={`Accept ${p.display_name}`}
          >
            Accept
          </button>
        )}
        {p.status === "outgoing" && (
          <span className="badge badge-warn">Request sent</span>
        )}
        {p.status === "friends" && <span className="badge">Friends</span>}
      </div>
    </li>
  );
}

function Associations({
  at,
  radiusM,
}: {
  at: Position | null;
  radiusM: number;
}) {
  const associations = useQuery({
    queryKey: ["associations", "nearby", at, radiusM],
    queryFn: ({ signal }) =>
      catalogApi.nearbyAssociations({ ...at!, radiusM }, signal),
    enabled: at !== null,
  });

  if (!at)
    return (
      <p className="muted">
        Choose where to search from to see associations near you.
      </p>
    );
  return (
    <>
      {associations.isPending && <p className="muted">Searching…</p>}
      <FormError error={associations.error} />
      {associations.data?.length === 0 && (
        <p>No verified associations within {radiusM / 1000} km yet.</p>
      )}
      {associations.data && associations.data.length > 0 && (
        <ul className="place-list" aria-label="Associations nearby">
          {associations.data.map((a) => (
            <li key={a.id}>
              <div>
                <strong>{a.name}</strong>
                <div className="muted">
                  {[a.city, a.country].filter(Boolean).join(", ")}
                </div>
              </div>
              <div className="place-meta">
                <span>{formatDistance(a.distance_m)}</span>
                <span className="muted">
                  {plural(a.open_needs, "open request", "open requests")}
                </span>
                <GoldApply associationId={a.id} associationName={a.name} />
              </div>
            </li>
          ))}
        </ul>
      )}
    </>
  );
}
