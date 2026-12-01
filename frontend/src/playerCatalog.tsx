import { useEffect, useState } from "react";

export type Player = {
  id: string;
  name: string;
  country: string;
  countryCode: string;
  qualification: string;
  route: string;
  bio: string;
  image: string | null;
  source: string;
  imageSource: string | null;
};

export function usePlayerCatalog() {
  const [players, setPlayers] = useState<Player[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    fetch("/api/player-catalog", { signal: controller.signal })
      .then(async (response) => {
        if (!response.ok) throw new Error("Catalog request failed");
        const data: unknown = await response.json();
        if (!Array.isArray(data)) throw new Error("Invalid player catalog");
        if (!controller.signal.aborted) setPlayers(data);
      })
      .catch(() => {
        if (!controller.signal.aborted) setFailed(true);
      });
    return () => controller.abort();
  }, [attempt]);

  function retry() {
    setFailed(false);
    setAttempt((value) => value + 1);
  }

  return { players, failed, retry };
}

export type PlayerCatalog = ReturnType<typeof usePlayerCatalog>;

export function PlayerCatalogStatus({ failed, retry }: PlayerCatalog) {
  return failed ? (
    <>
      <p role="alert">Couldn’t load the player catalog.</p>
      <button type="button" className="button button-outline" onClick={retry}>Retry</button>
    </>
  ) : (
    <p role="status">Loading players…</p>
  );
}
