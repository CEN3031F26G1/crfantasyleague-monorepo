import { useCallback, useEffect, useState, type FormEvent } from "react";
import { Link, Navigate } from "react-router-dom";
import { useAuth } from "./auth";
import { fetchJoinedLeagues, type League } from "./leagues";

export default function LeaguePage() {
  const { user, loading: authLoading } = useAuth();
  const [leagues, setLeagues] = useState<League[]>([]);
  const [publicLeagues, setPublicLeagues] = useState<League[]>([]);
  const [leaguesLoading, setLeaguesLoading] = useState(false);
  const [publicLeaguesLoading, setPublicLeaguesLoading] = useState(false);
  const [name, setName] = useState("");
  const [maxMembers, setMaxMembers] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [joiningLeagueId, setJoiningLeagueId] = useState<string | null>(null);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");

  const loadLeagues = useCallback(async () => {
    setLeaguesLoading(true);
    setError("");
    try {
      setLeagues(await fetchJoinedLeagues());
    } catch (requestError) {
      setError(
        requestError instanceof Error
          ? requestError.message
          : "We couldn’t load your leagues. Please try again.",
      );
    } finally {
      setLeaguesLoading(false);
    }
  }, []);

  const loadPublicLeagues = useCallback(async () => {
    setPublicLeaguesLoading(true);
    setError("");
    try {
      const response = await fetch("/api/leagues/public", {
        credentials: "include",
      });
      if (!response.ok) {
        throw new Error(
          response.status === 401
            ? "Your session expired. Sign in again to find public leagues."
            : "We couldn’t load public leagues. Please try again.",
        );
      }
      const data: League[] = await response.json();
      setPublicLeagues(data);
    } catch (requestError) {
      setError(
        requestError instanceof Error
          ? requestError.message
          : "We couldn’t load public leagues. Please try again.",
      );
    } finally {
      setPublicLeaguesLoading(false);
    }
  }, []);

  useEffect(() => {
    if (user) {
      void loadLeagues();
      void loadPublicLeagues();
    }
  }, [user, loadLeagues, loadPublicLeagues]);

  async function createLeague(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const trimmedName = name.trim();
    const memberLimit = Number(maxMembers);
    if (
      !trimmedName ||
      !Number.isSafeInteger(memberLimit) ||
      memberLimit < 1 ||
      memberLimit > 2_147_483_647
    ) {
      setError("Enter a league name and a positive whole-number member limit.");
      return;
    }

    setSubmitting(true);
    setError("");
    setSuccess("");
    try {
      const response = await fetch("/api/leagues", {
        method: "POST",
        credentials: "include",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ name: trimmedName, maxMembers: memberLimit }),
      });
      if (!response.ok) {
        const result: { error?: string } = await response.json();
        throw new Error(result.error || "We couldn’t create the league.");
      }
      const createdLeague: League = await response.json();
      setLeagues((currentLeagues) => [
        createdLeague,
        ...currentLeagues.filter((league) => league.id !== createdLeague.id),
      ]);
      setName("");
      setSuccess(`${createdLeague.name} created.`);
    } catch (requestError) {
      setError(
        requestError instanceof Error
          ? requestError.message
          : "We couldn’t create the league. Please try again.",
      );
    } finally {
      setSubmitting(false);
    }
  }

  async function joinLeague(league: League) {
    setJoiningLeagueId(league.id);
    setError("");
    setSuccess("");
    try {
      const response = await fetch(
        `/api/leagues/${encodeURIComponent(league.id)}/join`,
        {
          method: "POST",
          credentials: "include",
        },
      );
      if (!response.ok) {
        const result: { error?: string } = await response.json();
        throw new Error(result.error || "We couldn’t join the league.");
      }
      const joinedLeague: League = await response.json();
      setLeagues((currentLeagues) => [
        joinedLeague,
        ...currentLeagues.filter((current) => current.id !== joinedLeague.id),
      ]);
      setPublicLeagues((currentLeagues) =>
        currentLeagues.filter((current) => current.id !== joinedLeague.id),
      );
      setSuccess(`${joinedLeague.name} joined.`);
      await Promise.all([loadLeagues(), loadPublicLeagues()]);
    } catch (requestError) {
      setError(
        requestError instanceof Error
          ? requestError.message
          : "We couldn’t join the league. Please try again.",
      );
    } finally {
      setJoiningLeagueId(null);
    }
  }

  if (!authLoading && !user) return <Navigate to="/login" replace />;

  return (
    <section className="league-page" aria-labelledby="league-title">
      <div className="container league-content">
        <header className="league-heading">
          <span className="eyebrow gold">YOUR ACCOUNT</span>
          <h1 id="league-title">My leagues</h1>
          <p>Create a league with a name and a member limit.</p>
        </header>

        {authLoading ? (
          <p className="league-message" role="status">
            Checking your session…
          </p>
        ) : (
          <>
            <div className="league-layout">
              <form className="league-form" onSubmit={createLeague}>
                <h2>Create a league</h2>
                <label htmlFor="league-name">League name</label>
                <input
                  id="league-name"
                  name="name"
                  type="text"
                  autoComplete="off"
                  required
                  value={name}
                  onChange={(event) => setName(event.target.value)}
                />
                <label htmlFor="league-member-limit">Member limit</label>
                <input
                  id="league-member-limit"
                  name="maxMembers"
                  type="number"
                  min="1"
                  max="2147483647"
                  step="1"
                  required
                  value={maxMembers}
                  onChange={(event) => setMaxMembers(event.target.value)}
                />
                <button
                  className="button button-gold"
                  type="submit"
                  disabled={submitting}
                >
                  {submitting ? "Creating…" : "Create league"}
                </button>
              </form>

              <section className="league-list" aria-labelledby="league-list-title">
                <h2 id="league-list-title">Your leagues</h2>
                {leaguesLoading ? (
                  <p className="league-message" role="status">
                    Loading leagues…
                  </p>
                ) : leagues.length ? (
                  <ul>
                    {leagues.map((league) => (
                      <li key={league.id} className="league-card">
                        <h3>{league.name}</h3>
                        <p>
                          {league.memberCount} of {league.maxMembers} members
                        </p>
                        <Link
                          className="button button-small button-gold"
                          aria-label={`Build your team in ${league.name}`}
                          to={`/leagues/${encodeURIComponent(league.id)}/team`}
                        >
                          Build your team
                        </Link>
                      </li>
                    ))}
                  </ul>
                ) : (
                  <p className="league-message">
                    You haven’t joined a league yet.
                  </p>
                )}
              </section>
            </div>
            <section className="league-form league-invite" aria-labelledby="league-invite-title">
              <h2 id="league-invite-title">Join a private league</h2>
              <label htmlFor="league-invite-code">Invite code</label>
              <input
                id="league-invite-code"
                name="inviteCode"
                type="text"
                autoComplete="off"
                autoCapitalize="none"
                spellCheck={false}
                aria-describedby="league-invite-status"
              />
              <p id="league-invite-status" className="league-message">
                Joining by invite code is not available yet.
              </p>
              <button className="button button-gold" type="button" disabled>Join</button>
            </section>
            <section
              className="league-list"
              aria-labelledby="public-league-list-title"
            >
              <h2 id="public-league-list-title">Explore public leagues</h2>
              {publicLeaguesLoading ? (
                <p className="league-message" role="status">
                  Loading public leagues…
                </p>
              ) : publicLeagues.length ? (
                <ul>
                  {publicLeagues.map((league) => (
                    <li key={league.id} className="league-card">
                      <h3>{league.name}</h3>
                      <p>
                        {league.memberCount} of {league.maxMembers} members
                      </p>
                      <button
                        className="button button-gold"
                        type="button"
                        disabled={joiningLeagueId !== null}
                        onClick={() => void joinLeague(league)}
                      >
                        {joiningLeagueId === league.id ? "Joining…" : `Join ${league.name}`}
                      </button>
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="league-message">
                  No public leagues are open to join right now.
                </p>
              )}
            </section>
            {error && (
              <p className="league-feedback error" role="alert">
                {error}
              </p>
            )}
            {success && (
              <p className="league-feedback" role="status">
                {success}
              </p>
            )}
          </>
        )}
      </div>
    </section>
  );
}
