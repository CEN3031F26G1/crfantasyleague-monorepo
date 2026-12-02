function rosterURL(leagueId: string) {
  return `/api/leagues/${encodeURIComponent(leagueId)}/roster`;
}

export async function fetchRoster(leagueId: string, signal: AbortSignal): Promise<string[]> {
  const response = await fetch(rosterURL(leagueId), { credentials: "include", signal });
  if (!response.ok) throw new Error("Couldn’t load your roster.");
  const { playerIds } = await response.json() as { playerIds?: unknown };
  if (!Array.isArray(playerIds) || !playerIds.every((id) => typeof id === "string")) {
    throw new Error("Couldn’t read your saved roster.");
  }
  return playerIds;
}

export async function putRoster(leagueId: string, playerIds: string[]) {
  const response = await fetch(rosterURL(leagueId), {
    method: "PUT",
    credentials: "include",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ playerIds }),
  });
  if (!response.ok) {
    const body: unknown = await response.json().catch(() => null);
    throw new Error(
      body && typeof body === "object" && "error" in body && typeof body.error === "string"
        ? body.error
        : "Couldn’t save your roster. Try again.",
    );
  }
}
