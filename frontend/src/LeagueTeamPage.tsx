import { Link } from "react-router-dom";
import LeagueMemberPage from "./LeagueMemberPage";
import TeamBuilder from "./TeamBuilder";
import { PlayerCatalogStatus, type PlayerCatalog } from "./playerCatalog";

export default function LeagueTeamPage({ catalog }: { catalog: PlayerCatalog }) {
  return (
    <LeagueMemberPage notJoinedMessage="Join this league before building a team.">
      {(league) => catalog.players ? (
        <TeamBuilder league={league} players={catalog.players} />
      ) : (
        <div className="container catalog-field">
          <Link to="/leagues" className="inline-link team-leagues-back">Back to leagues</Link>
          <PlayerCatalogStatus {...catalog} />
        </div>
      )}
    </LeagueMemberPage>
  );
}
