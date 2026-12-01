export type League = {
  id: string;
  name: string;
  maxMembers: number;
  memberCount: number;
  isPrivate?: boolean;
  inviteCode?: string;
};

export async function fetchJoinedLeagues(signal?: AbortSignal): Promise<League[]> {
  const response = await fetch("/api/leagues", { credentials: "include", signal });
  if (!response.ok) {
    throw new Error(
      response.status === 401
        ? "Your session expired. Sign in again to view your leagues."
        : "We couldn’t load your leagues. Please try again.",
    );
  }
  return response.json();
}
