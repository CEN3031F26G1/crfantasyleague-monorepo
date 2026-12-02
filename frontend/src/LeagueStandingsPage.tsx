import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import LeagueMemberPage from "./LeagueMemberPage";
import LeagueStandingsTable, { type Standing } from "./LeagueStandingsTable";

function WorldFinalsReplay({ leagueId }: { leagueId: string }) {
  const [standings, setStandings] = useState<Standing[] | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    const controller = new AbortController();
    fetch(`/api/leagues/${encodeURIComponent(leagueId)}/world-finals-replay`, {
      credentials: "include", signal: controller.signal,
    })
      .then(async (response) => {
        if (!response.ok) throw new Error("Standings request failed");
        const data: unknown = await response.json();
        if (!Array.isArray(data)) throw new Error("Invalid standings response");
        if (!controller.signal.aborted) setStandings(data);
      })
      .catch(() => {
        if (!controller.signal.aborted) setFailed(true);
      });
    return () => controller.abort();
  }, [leagueId]);

  return (
    <>
      <p><strong>CRL 2026 World Finals replay.</strong> Points use current saved rosters, not historical teams.</p>
      {failed ? <p role="alert">Couldn’t load replay standings.</p>
        : standings ? <LeagueStandingsTable standings={standings} />
        : <p role="status">Loading replay standings…</p>}
    </>
  );
}

export default function LeagueStandingsPage() {
  return (
    <LeagueMemberPage notJoinedMessage="Join this league to see its standings.">
      {(league) => (
        <section className="league-page" aria-labelledby="standings-title">
          <div className="container league-content">
            <Link to="/leagues" className="inline-link">Back to leagues</Link>
            <header className="league-heading">
              <h1 id="standings-title">{league.name} standings</h1>
            </header>
            <WorldFinalsReplay key={league.id} leagueId={league.id} />
          </div>
        </section>
      )}
    </LeagueMemberPage>
  );
}
