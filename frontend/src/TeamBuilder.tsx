import { useState, type DragEvent } from "react";
import { Plus, X } from "lucide-react";
import { Link } from "react-router-dom";
import { Flag, PlayerPortrait, players, type Player } from "./components";
import type { League } from "./leagues";
import "./team-builder.css";

const playerDragType = "application/x-royale-fantasy-player";
const maxRosterSize = 4;

function loadSavedRoster(storageKey: string): Player[] | null {
  try {
    const saved = localStorage.getItem(storageKey);
    if (saved === null) return null;

    const ids: unknown = JSON.parse(saved);
    if (!Array.isArray(ids)) return null;

    const savedPlayers = [...new Set(ids)].flatMap((id) => {
      const player = players.find((entry) => entry.id === id);
      return player ? [player] : [];
    }).slice(0, maxRosterSize);
    return savedPlayers.length ? savedPlayers : null;
  } catch {
    return null;
  }
}

export default function TeamBuilder({ userId, league }: { userId: string; league: League }) {
  const storageKey = `royale-fantasy:roster:${userId}:league:${league.id}`;
  const [{ roster, editing }, setRosterState] = useState(() => {
    const savedRoster = loadSavedRoster(storageKey);
    return { roster: savedRoster ?? [], editing: savedRoster === null };
  });
  const [saveError, setSaveError] = useState(false);
  const rosterFull = roster.length >= maxRosterSize;
  const emptySlots = editing ? maxRosterSize - roster.length : 0;

  function saveRoster() {
    try {
      localStorage.setItem(storageKey, JSON.stringify(roster.map((player) => player.id)));
      setSaveError(false);
      setRosterState({ roster, editing: false });
    } catch {
      setSaveError(true);
    }
  }

  function addPlayer(player: Player) {
    setRosterState((current) =>
      !current.editing ||
      current.roster.length >= maxRosterSize ||
      current.roster.some((entry) => entry.id === player.id)
        ? current
        : { ...current, roster: [...current.roster, player] },
    );
  }

  function removePlayer(player: Player) {
    setRosterState((current) => current.editing
      ? { ...current, roster: current.roster.filter((entry) => entry.id !== player.id) }
      : current,
    );
  }

  function dropPlayer(event: DragEvent<HTMLElement>) {
    if (!editing || rosterFull || !event.dataTransfer.types.includes(playerDragType)) return;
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
            if (!editing || rosterFull || !event.dataTransfer.types.includes(playerDragType)) return;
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
              disabled={editing && roster.length === 0}
              onClick={editing ? saveRoster : () => setRosterState({ roster, editing: true })}
            >
              {editing ? "Save" : "Edit"}
            </button>
          </div>
          {editing && (
            <p role="status">
              {rosterFull
                ? "Team is full. Remove a player to pick another."
                : `Pick up to ${maxRosterSize} players. Click a card below or drag it here.`}
            </p>
          )}
          {saveError && <p role="alert">Couldn’t save your team in this browser. Try again.</p>}
          <ul className="team-card-grid team-roster-cards" aria-label="Selected players">
            {roster.map((player) => (
              <li key={player.id}>
                <button
                  type="button"
                  className="team-roster-player"
                  aria-label={editing ? `Remove ${player.name} from team` : player.name}
                  disabled={!editing}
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
              const canPick = editing && !rosterFull && !selected;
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
