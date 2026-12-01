import LeagueMemberPage from "./LeagueMemberPage";
import TeamBuilder from "./TeamBuilder";

export default function LeagueTeamPage() {
  return (
    <LeagueMemberPage notJoinedMessage="Join this league before building a team.">
      {(league, userId) => <TeamBuilder league={league} userId={userId} />}
    </LeagueMemberPage>
  );
}
