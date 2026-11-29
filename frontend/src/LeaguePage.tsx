import { useCallback, useEffect, useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { useAuth } from "./auth";

type League = {
  id: string;
  name: string;
  maxMembers: number;
  memberCount: number;
};

export default function LeaguePage() {
  const { user, loading: authLoading } = useAuth();
  const [leagues, setLeagues] = useState<League[]>([]);
  const [leaguesLoading, setLeaguesLoading] = useState(false);
  const [name, setName] = useState("");
  const [maxMembers, setMaxMembers] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");

  const loadLeagues = useCallback(async () => {
    setLeaguesLoading(true);
    setError("");
    try {
      const response = await fetch("/api/leagues", {
        credentials: "include",
      });
      if (!response.ok) {
        throw new Error(
          response.status === 401
            ? "Your session expired. Sign in again to view your leagues."
            : "We couldn’t load your leagues. Please try again.",
        );
      }
      const data: League[] = await response.json();
      setLeagues(data);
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

  useEffect(() => {
    if (user) void loadLeagues();
  }, [user, loadLeagues]);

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
        ) : !user ? (
          <div className="league-sign-in">
            <p>Sign in to create and view your leagues.</p>
            <Link to="/login" className="button button-gold">
              Sign in
            </Link>
          </div>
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
