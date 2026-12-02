import { Link } from "react-router-dom";
import LeagueMemberPage from "./LeagueMemberPage";
import LeagueStandingsTable from "./LeagueStandingsTable";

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
            <LeagueStandingsTable standings={[]} />
          </div>
        </section>
      )}
    </LeagueMemberPage>
  );
}
