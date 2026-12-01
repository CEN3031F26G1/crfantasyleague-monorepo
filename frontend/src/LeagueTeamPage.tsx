import { useEffect, useState } from "react";
import { Link, Navigate, useParams } from "react-router-dom";
import { useAuth } from "./auth";
import { fetchJoinedLeagues, type League } from "./leagues";
import TeamBuilder from "./TeamBuilder";

type LeagueLookup =
  | { status: "loading" }
  | { status: "found"; league: League }
  | { status: "not-joined" }
  | { status: "error"; message: string };

function LeagueTeam({ leagueId, userId }: { leagueId: string; userId: string }) {
  const [lookup, setLookup] = useState<LeagueLookup>({ status: "loading" });

  useEffect(() => {
    const controller = new AbortController();
    fetchJoinedLeagues(controller.signal)
      .then((leagues) => {
        if (controller.signal.aborted) return;
        const league = leagues.find((entry) => entry.id === leagueId);
        setLookup(league ? { status: "found", league } : { status: "not-joined" });
      })
      .catch((error: unknown) => {
        if (controller.signal.aborted) return;
        setLookup({
          status: "error",
          message: error instanceof Error ? error.message : "We couldn’t load your league.",
        });
      });
    return () => controller.abort();
  }, [leagueId]);

  if (lookup.status === "loading") {
    return <p className="container" role="status">Loading league…</p>;
  }

  if (lookup.status === "found") {
    return <TeamBuilder userId={userId} league={lookup.league} />;
  }

  return (
    <div className="container catalog-field">
      <p role="alert">
        {lookup.status === "not-joined"
          ? "Join this league before building a team."
          : lookup.message}
      </p>
      <Link to="/leagues" className="button button-outline">Back to leagues</Link>
    </div>
  );
}

export default function LeagueTeamPage() {
  const { leagueId } = useParams<"leagueId">();
  const { user, loading } = useAuth();

  if (loading) return <p className="container" role="status">Checking session…</p>;
  if (!user) return <Navigate to="/login" replace />;
  if (!leagueId) return <Navigate to="/leagues" replace />;

  return <LeagueTeam key={`${user.userID}:${leagueId}`} userId={user.userID} leagueId={leagueId} />;
}
