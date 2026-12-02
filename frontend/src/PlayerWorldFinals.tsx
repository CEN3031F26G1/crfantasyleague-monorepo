import { useEffect, useId, useState } from "react";

type Series = {
  id: string;
  date?: string;
  opponent?: string;
  result: "win" | "loss" | "draw";
  gamesWon?: number;
  gamesLost?: number;
  fantasyPoints?: number;
};

type Stats = {
  wins: number;
  losses: number;
  draws: number;
  gamesWon?: number;
  fantasyPoints?: number;
  series: Series[];
};

const outcomes = { win: "Win", loss: "Loss", draw: "Draw" };

export default function PlayerWorldFinals({ playerId }: { playerId: string }) {
  const headingId = useId();
  const [stats, setStats] = useState<Stats | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    const controller = new AbortController();
    fetch(`/api/players/${encodeURIComponent(playerId)}/stats`, { signal: controller.signal })
      .then(async (response) => {
        if (!response.ok) throw new Error("Stats request failed");
        const data: Stats = await response.json();
        if (!Array.isArray(data?.series)) throw new Error("Invalid stats response");
        if (!controller.signal.aborted) setStats(data);
      })
      .catch(() => {
        if (!controller.signal.aborted) setFailed(true);
      });
    return () => controller.abort();
  }, [playerId]);

  return (
    <section className="profile-performance" aria-labelledby={headingId}>
      <h3 id={headingId}>World Finals performance</h3>
      {failed ? <p role="alert">Couldn’t load player stats.</p>
        : !stats ? <p role="status">Loading player stats…</p>
        : stats.series.length === 0 ? <p>No World Finals results recorded.</p>
        : (
          <>
            <dl className="profile-performance-totals">
              <div><dt>Series (W–L–D)</dt><dd>{stats.wins}–{stats.losses}–{stats.draws}</dd></div>
              {stats.gamesWon !== undefined && <div><dt>Games won</dt><dd>{stats.gamesWon}</dd></div>}
              <div><dt>Fantasy points</dt><dd>{stats.fantasyPoints ?? "Not scored yet"}</dd></div>
            </dl>
            <details>
              <summary>Series results ({stats.series.length})</summary>
              <ul className="profile-series">
                {stats.series.map((series) => (
                  <li key={series.id}>
                    <span>
                      {outcomes[series.result]}{series.opponent && ` vs ${series.opponent}`}
                      {series.gamesWon !== undefined && series.gamesLost !== undefined && `: ${series.gamesWon}–${series.gamesLost}`}
                    </span>
                    {series.fantasyPoints !== undefined && <span>{series.fantasyPoints} pts</span>}
                  </li>
                ))}
              </ul>
            </details>
          </>
        )}
    </section>
  );
}
