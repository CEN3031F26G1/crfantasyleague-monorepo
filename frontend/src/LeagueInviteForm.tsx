import { useState, type FormEvent } from "react";
import type { League } from "./leagues";

export default function LeagueInviteForm({ onJoined }: { onJoined: (league: League) => void }) {
  const endpoint = import.meta.env.VITE_LEAGUE_INVITE_PATH;
  const available = typeof endpoint === "string" && endpoint.startsWith("/api/");
  const [inviteCode, setInviteCode] = useState("");
  const [joining, setJoining] = useState(false);
  const [feedback, setFeedback] = useState<{ type: "error" | "success"; message: string } | null>(null);

  async function joinByInvite(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const code = inviteCode.trim();
    if (!available || !code || joining) return;

    setJoining(true);
    setFeedback(null);
    try {
      const response = await fetch(endpoint, {
        method: "POST",
        credentials: "include",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ inviteCode: code }),
      });
      if (!response.ok) {
        if (response.status === 401) throw new Error("Your session expired. Sign in again to join a league.");
        const error: { error?: string } | null = await response.json().catch(() => null);
        throw new Error(error?.error || "We couldn’t join the league. Please try again.");
      }

      const league: League = await response.json();
      if (typeof league?.id !== "string" || typeof league.name !== "string" ||
          !Number.isInteger(league.maxMembers) || !Number.isInteger(league.memberCount)) {
        throw new Error("We couldn’t confirm the league membership. Check Your leagues and try again.");
      }
      onJoined(league);
      setInviteCode("");
      setFeedback({ type: "success", message: `${league.name} joined.` });
    } catch (error) {
      setFeedback({
        type: "error",
        message: error instanceof Error && error.message && !(error instanceof SyntaxError || error instanceof TypeError)
          ? error.message
          : "We couldn’t join the league. Please try again.",
      });
    } finally {
      setJoining(false);
    }
  }

  return (
    <section className="league-invite" aria-labelledby="league-invite-title">
      <form className="league-form" onSubmit={joinByInvite}>
        <h2 id="league-invite-title">Join a private league</h2>
        <label htmlFor="league-invite-code">Invite code</label>
        <input
          id="league-invite-code"
          name="inviteCode"
          type="text"
          value={inviteCode}
          onChange={(event) => setInviteCode(event.target.value)}
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          disabled={joining}
          aria-describedby={available ? undefined : "league-invite-status"}
        />
        {!available && (
          <p id="league-invite-status" className="league-message">Joining by invite code is not available yet.</p>
        )}
        {feedback && (
          <p className={`league-feedback ${feedback.type}`} role={feedback.type === "error" ? "alert" : "status"}>
            {feedback.message}
          </p>
        )}
        <button className="button button-gold" type="submit" disabled={!available || !inviteCode.trim() || joining}>
          {joining ? "Joining…" : "Join"}
        </button>
      </form>
    </section>
  );
}
