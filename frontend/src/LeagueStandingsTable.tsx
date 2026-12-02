export type Standing = {
  teamId: string;
  teamName: string;
  position: number | null;
  points: number | null;
  isYourTeam?: boolean;
};

export default function LeagueStandingsTable({ standings }: { standings: readonly Standing[] }) {
  return (
    <div className="league-list standings-panel">
      <table className="standings-table" aria-labelledby="standings-title">
        <thead>
          <tr>
            <th scope="col">Position</th>
            <th scope="col">Team</th>
            <th scope="col">Points</th>
          </tr>
        </thead>
        <tbody>
          {standings.map((standing) => (
            <tr key={standing.teamId}>
              <td>{standing.position ?? "—"}</td>
              <th scope="row">
                {standing.teamName}
                {standing.isYourTeam && <span className="standings-own-team">Your team</span>}
              </th>
              <td>{standing.points ?? "No score yet"}</td>
            </tr>
          ))}
          {standings.length === 0 && (
            <tr>
              <td colSpan={3} className="standings-empty league-message">No scores yet.</td>
            </tr>
          )}
        </tbody>
      </table>
    </div>
  );
}
