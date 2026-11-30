import { Flag, PlayerPortrait, players } from "./components";

export default function TeamBuilder() {
  return (
    <div className="catalog-page">
      <header className="catalog-banner">
        <div className="container">
          <h1>Build your <span>team.</span></h1>
          <p>Meet the players available for your fantasy team.</p>
        </div>
      </header>

      <div className="container catalog-field">
        <p className="catalog-results-line">{players.length} available players</p>
        <div className="player-grid">
          {players.map((player) => (
            <article className="player-card" key={player.id}>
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
            </article>
          ))}
        </div>
      </div>
    </div>
  );
}
