import { useEffect, useState, type DragEvent } from "react";
import { Plus, X } from "lucide-react";
import { Link } from "react-router-dom";
import { Flag, PlayerPortrait } from "./components";
import type { Player } from "./playerCatalog";
import type { League } from "./leagues";
import { fetchRoster, putRoster } from "./rosters";
import "./team-builder.css";

const playerDragType = "application/x-royale-fantasy-player";
const maxRosterSize = 4;

type RosterState = { roster: Player[]; editing: boolean };

export default function TeamBuilder({ league, players }: { league: League; players: Player[] }) {
  const [rosterState, setRosterState] = useState<RosterState | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [loadAttempt, setLoadAttempt] = useState(0);
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<string | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    fetchRoster(league.id, controller.signal)
      .then((ids) => {
        if (controller.signal.aborted) return;
        const roster = ids.map((id) => {
          const player = players.find((entry) => entry.id === id);
          // Don't drop a saved pick just because it isn't in this catalog build.
          if (!player) throw new Error("A saved player is missing from this version of the catalog.");
          return player;
        });
        setRosterState({ roster, editing: roster.length === 0 });
      })
      .catch((error: unknown) => {
        if (!controller.signal.aborted) {
          setLoadError(error instanceof Error ? error.message : "Couldn’t load your roster.");
        }
      });
    return () => controller.abort();
  }, [league.id, loadAttempt, players]);

  if (!rosterState) {
    return (
      <div className="container catalog-field">
        <Link to="/leagues" className="inline-link team-leagues-back">Back to leagues</Link>
        {loadError ? (
          <>
            <p role="alert">{loadError}</p>
            <button type="button" className="button button-outline" onClick={() => {
              setLoadError(null);
              setLoadAttempt((attempt) => attempt + 1);
            }}>Retry</button>
          </>
        ) : <p role="status">Loading roster…</p>}
      </div>
    );
  }

  const { roster, editing } = rosterState;
  const canEdit = editing && !saving;
  const rosterFull = roster.length >= maxRosterSize;
  const emptySlots = editing ? Math.max(0, maxRosterSize - roster.length) : 0;

  async function saveRoster() {
    if (!canEdit || roster.length === 0 || roster.length > maxRosterSize) return;
    setSaving(true);
    setSaveError(null);
    try {
      await putRoster(league.id, roster.map((player) => player.id));
      setRosterState({ roster, editing: false });
    } catch (error: unknown) {
      setSaveError(error instanceof Error ? error.message : "Couldn’t save your roster. Try again.");
    } finally {
      setSaving(false);
    }
  }

  function addPlayer(player: Player) {
    setRosterState((current) =>
      !canEdit || !current?.editing ||
      current.roster.length >= maxRosterSize ||
      current.roster.some((entry) => entry.id === player.id)
        ? current
        : { ...current, roster: [...current.roster, player] },
    );
  }

  function removePlayer(player: Player) {
    setRosterState((current) => canEdit && current?.editing
      ? { ...current, roster: current.roster.filter((entry) => entry.id !== player.id) }
      : current,
    );
  }

  function dropPlayer(event: DragEvent<HTMLElement>) {
    if (!canEdit || rosterFull || !event.dataTransfer.types.includes(playerDragType)) return;
    event.preventDefault();
    const playerId = event.dataTransfer.getData(playerDragType);
    const player = players.find((entry) => entry.id === playerId);
    if (player) addPlayer(player);
  }

  return (
    <div className="catalog-page">
      <div className="container catalog-field">
        <Link to="/leagues" className="inline-link team-leagues-back">Back to leagues</Link>
        <section
          aria-labelledby="team-roster-title"
          className="team-roster"
          data-editing={editing}
          onDragOver={(event) => {
            if (!canEdit || rosterFull || !event.dataTransfer.types.includes(playerDragType)) return;
            event.preventDefault();
            event.dataTransfer.dropEffect = "move";
          }}
          onDrop={dropPlayer}
        >
          <div className="team-roster-heading">
            <h1 id="team-roster-title">{league.name} roster</h1>
            <button
              type="button"
              className={`button button-small ${editing ? "team-save" : "button-gold"}`}
              disabled={saving || (editing && (roster.length === 0 || roster.length > maxRosterSize))}
              onClick={editing ? () => void saveRoster() : () => setRosterState({ roster, editing: true })}
            >
              {saving ? "Saving…" : editing ? "Save" : "Edit"}
            </button>
          </div>
          {editing && (
            <p role="status">
              {rosterFull
                ? "Team is full. Remove a player to pick another."
                : `Pick up to ${maxRosterSize} players. Click a card below or drag it here.`}
            </p>
          )}
          {saveError && <p role="alert">{saveError}</p>}
          <ul className="team-card-grid team-roster-cards" aria-label="Selected players">
            {roster.map((player) => (
              <li key={player.id}>
                <button
                  type="button"
                  className="team-roster-player"
                  aria-label={editing ? `Remove ${player.name} from team` : player.name}
                  disabled={!canEdit}
                  onClick={() => removePlayer(player)}
                >
                  <span className="team-roster-portrait"><PlayerPortrait player={player} /></span>
                  <span className="team-roster-player-name">{player.name}</span>
                  {editing && <X className="team-roster-remove" size={14} aria-hidden="true" />}
                </button>
              </li>
            ))}
            {Array.from({ length: emptySlots }, (_, index) => (
              <li key={`slot-${index}`} className="team-roster-slot" aria-hidden="true">
                <Plus size={20} />
              </li>
            ))}
          </ul>
        </section>

        <section aria-labelledby="team-players-title">
          <h2 id="team-players-title" className="team-players-title">Available players</h2>
          <div className="team-card-grid">
            {players.map((player) => {
              const selected = roster.some((entry) => entry.id === player.id);
              const canPick = canEdit && !rosterFull && !selected;
              return (
                <article
                  className="player-card team-pool-card"
                  key={player.id}
                  data-selected={selected}
                >
                  <div className="player-card-top">
                    <PlayerPortrait player={player} />
                  </div>
                  <div className="player-card-body">
                    <div className="player-card-heading">
                      <h2>{player.name}</h2>
                    </div>
                    <p className="player-country">
                      <Flag player={player} /> {player.country}
                    </p>
                  </div>
                  {selected && <span className="team-pool-selected">Selected</span>}
                  <button
                    type="button"
                    className="team-pool-pick"
                    aria-label={canPick ? `Add ${player.name} to team` : player.name}
                    aria-disabled={!canPick}
                    tabIndex={editing ? undefined : -1}
                    draggable={canPick}
                    onClick={() => addPlayer(player)}
                    onDragStart={(event) => {
                      const card = event.currentTarget.parentElement;
                      if (card) {
                        event.dataTransfer.setDragImage(card, card.offsetWidth / 2, card.offsetHeight / 2);
                      }
                      event.dataTransfer.setData(playerDragType, player.id);
                      event.dataTransfer.effectAllowed = "move";
                    }}
                  />
                </article>
              );
            })}
          </div>
        </section>
      </div>
    </div>
  );
}
