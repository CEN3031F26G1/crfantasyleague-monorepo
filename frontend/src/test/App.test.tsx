import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, it, vi } from "vitest";
import App from "../App";
import { AuthProvider } from "../auth";
import players from "../../../backend/data/players.json";

type TestLeague = {
  id: string;
  name: string;
  maxMembers: number;
  memberCount: number;
  isPrivate?: boolean;
  inviteCode?: string;
};

function mount(
  path = "/",
  signedIn = false,
  leagues: TestLeague[] = [],
  publicLeagues: TestLeague[] = [],
  savedRosters = new Map<string, string[]>(),
) {
  const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input);
    if (url === "/api/players") return Response.json(players);
    if (/^\/api\/players\/[^/]+\/stats$/.test(url)) {
      return Response.json({ wins: 0, losses: 0, draws: 0, series: [] });
    }
    if (url === "/auth/logout") return new Response(null, { status: 204 });
    if (url === "/api/leagues/public") {
      if (!signedIn) return new Response(null, { status: 401 });
      return Response.json(
        publicLeagues.filter(
          (publicLeague) =>
            !leagues.some((league) => league.id === publicLeague.id),
        ),
      );
    }
    const joinMatch = url.match(/^\/api\/leagues\/(\d+)\/join$/);
    if (joinMatch && init?.method === "POST") {
      if (!signedIn) return new Response(null, { status: 401 });
      const league = publicLeagues.find(
        (publicLeague) => publicLeague.id === joinMatch[1],
      );
      if (!league || leagues.some((member) => member.id === league.id)) {
        return Response.json({ error: "Public league not found" }, { status: 404 });
      }
      if (league.memberCount >= league.maxMembers) {
        return Response.json({ error: "This league is full" }, { status: 409 });
      }
      const joinedLeague = { ...league, memberCount: league.memberCount + 1 };
      leagues.unshift(joinedLeague);
      return Response.json(joinedLeague);
    }
    if (/^\/api\/leagues\/\d+\/world-finals-replay$/.test(url)) return Response.json([]);
    const rosterMatch = url.match(/^\/api\/leagues\/(\d+)\/roster$/);
    if (rosterMatch) {
      if (!signedIn) return new Response(null, { status: 401 });
      const leagueId = rosterMatch[1];
      if (!leagues.some((league) => league.id === leagueId)) {
        return new Response(null, { status: 404 });
      }
      if (init?.method === "PUT") {
        const { playerIds } = JSON.parse(String(init.body)) as { playerIds: string[] };
        savedRosters.set(leagueId, playerIds);
        return new Response(null, { status: 204 });
      }
      return Response.json({ playerIds: savedRosters.get(leagueId) ?? [] });
    }
    if (url === "/api/leagues") {
      if (!signedIn) return new Response(null, { status: 401 });
      if (init?.method === "POST") {
        const request = JSON.parse(String(init.body)) as {
          name: string;
          maxMembers: number;
          isPrivate?: boolean;
        };
        const league = {
          id: "42",
          name: request.name,
          maxMembers: request.maxMembers,
          memberCount: 1,
          ...(request.isPrivate ? { isPrivate: true, inviteCode: "OWNER-CODE" } : {}),
        };
        leagues.unshift(league);
        return Response.json(league, { status: 201 });
      }
      return Response.json(leagues);
    }
    return signedIn
      ? Response.json({
          userID: "123",
          username: "arenafan",
          globalName: "Arena Fan",
          avatarUrl: "",
          expiresAt: new Date(Date.now() + 3600_000).toISOString(),
        })
      : new Response(null, { status: 401 });
  });
  vi.stubGlobal("fetch", fetchMock);
  const view = render(
    <MemoryRouter initialEntries={[path]}>
      <AuthProvider>
        <App />
      </AuthProvider>
    </MemoryRouter>,
  );
  return { fetchMock, unmount: view.unmount };
}

describe("public frontend", () => {
  it("shows the landing page and a public player catalog link", async () => {
    mount();
    expect(
      screen.getByRole("heading", { name: /Your roster. Their moment./ }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: /Explore the players/ }),
    ).toHaveAttribute("href", "/players");
    expect(
      await screen.findByRole("link", { name: /Sign in with Discord/ }),
    ).toHaveAttribute("href", "/login");
    expect(screen.getByRole("link", { name: "Build your team" })).toHaveAttribute("href", "/leagues");
    const footer = within(screen.getByRole("contentinfo"));
    expect(footer.getAllByRole("link")).toHaveLength(1);
    expect(footer.getByRole("link", { name: "Royale Fantasy home" })).toHaveAttribute("href", "/");
  });

  it("fetches all 16 sourced qualifiers without signing in", async () => {
    const { fetchMock } = mount("/players");
    expect(
      await screen.findAllByRole("button", { name: /Player profile/ }),
    ).toHaveLength(16);
    expect(fetchMock).toHaveBeenCalledWith("/api/players", expect.objectContaining({
      signal: expect.any(AbortSignal),
    }));
    expect(new Set(players.map((p) => p.id)).size).toBe(16);
    for (const player of players) {
      expect(
        screen.getByRole("heading", { name: player.name }),
      ).toBeInTheDocument();
      expect(player.source.startsWith("https://liquipedia.net/")).toBe(true);
    }
  });

  it("filters by player and country, supports an empty state, and clears filters", async () => {
    mount("/players");
    const user = userEvent.setup();
    const input = await screen.findByRole("searchbox");
    await user.type(input, "Japan");
    expect(
      screen.getAllByRole("button", { name: /Player profile/ }),
    ).toHaveLength(2);
    await user.clear(input);
    await user.type(input, "no-such-player");
    expect(
      screen.getByRole("heading", { name: "No players found" }),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Reset filters" }));
    expect(
      screen.getAllByRole("button", { name: /Player profile/ }),
    ).toHaveLength(16);
  });

  it("supports shareable qualification filters", async () => {
    mount("/players?route=champions-cup");
    expect(
      await screen.findAllByRole("button", { name: /Player profile/ }),
    ).toHaveLength(2);
    expect(screen.getByRole("heading", { name: "Hermit" })).toBeInTheDocument();
    expect(
      screen.getByRole("heading", { name: "Midnight" }),
    ).toBeInTheDocument();
  });

  it("opens a player profile with initials and sources when no photo is available", async () => {
    mount("/players?q=Hermit");
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: /Player profile/ }));
    const dialog = screen.getByRole("dialog", { name: "Hermit" });
    expect(within(dialog).getByText("H")).toBeInTheDocument();
    expect(within(dialog).queryByText(/A verified profile image is not available/)).toBeNull();
    expect(
      within(dialog).getByRole("link", { name: /Player source/ }),
    ).toHaveAttribute("href", expect.stringContaining("liquipedia.net"));
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("shows World Finals results and fantasy points in a public player profile", async () => {
    const user = userEvent.setup();
    const path = "/api/players/mohamed-light/stats";
    const { fetchMock } = mount("/players?q=Mohamed%20Light");
    const fetchOther = fetchMock.getMockImplementation()!;
    fetchMock.mockImplementation(async (input, init) => String(input) === path
      ? Response.json({
          wins: 1, losses: 0, draws: 0, gamesWon: 3, fantasyPoints: 10,
          series: [{ id: "grand-final", result: "win", opponent: "Pedro", gamesWon: 3, gamesLost: 1, fantasyPoints: 10 }],
        })
      : fetchOther(input, init));

    await user.click(await screen.findByRole("button", { name: "Player profile: Mohamed Light" }));
    const performance = within(await screen.findByRole("region", { name: "World Finals performance" }));
    expect(await performance.findByText("1–0–0")).toBeVisible();
    expect(performance.getByText("Fantasy points")).toBeVisible();
    expect(performance.getByText("10")).toBeVisible();
    await user.click(performance.getByText("Series results (1)"));
    expect(performance.getByText("Win vs Pedro: 3–1")).toBeVisible();
    expect(performance.getByText("10 pts")).toBeVisible();
  });

  it("retries a failed catalog request and displays the server's player list", async () => {
    const user = userEvent.setup();
    let catalogRequests = 0;
    vi.stubGlobal("fetch", vi.fn(async (input: RequestInfo | URL) => {
      if (String(input) !== "/api/players") return new Response(null, { status: 401 });
      if (++catalogRequests === 1) return new Response(null, { status: 503 });
      return Response.json([players[0]]);
    }));
    render(
      <MemoryRouter initialEntries={["/players"]}>
        <AuthProvider>
          <App />
        </AuthProvider>
      </MemoryRouter>,
    );

    expect(await screen.findByRole("alert")).toHaveTextContent("Couldn’t load the player catalog");
    await user.click(screen.getByRole("button", { name: "Retry" }));
    expect(await screen.findAllByRole("button", { name: /Player profile/ })).toHaveLength(1);
    expect(screen.getByText(/of 1 players/)).toBeInTheDocument();
  });

  it("uses the actual backend OAuth entry point and displays cancellation errors", () => {
    mount("/login?error=cancelled");
    expect(
      screen.getByRole("link", { name: /Continue with Discord/ }),
    ).toHaveAttribute("href", "/auth/login");
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Discord sign-in was cancelled",
    );
    const privacy = within(screen.getByRole("region", { name: "Your privacy" }));
    expect(privacy.getAllByRole("listitem")).toHaveLength(3);
    expect(privacy.getByText("Your password stays with Discord.")).toBeInTheDocument();
  });

  it("renders a not found page", () => {
    mount("/missing");
    expect(
      screen.getByRole("heading", { name: /This page isn’t in the deck/ }),
    ).toBeInTheDocument();
  });
});

describe("authentication UI", () => {
  it("redirects the old standalone team builder to My leagues", async () => {
    mount("/team-builder", true);
    expect(await screen.findByRole("heading", { name: "My leagues" })).toBeVisible();
  });

  it("redirects signed-out visitors from My leagues to Discord sign-in", async () => {
    const { fetchMock } = mount("/leagues");
    expect(await screen.findByRole("link", { name: /Continue with Discord/ })).toBeVisible();
    expect(screen.queryByRole("heading", { name: "My leagues" })).toBeNull();
    expect(fetchMock.mock.calls.some(([input]) => String(input).startsWith("/api/leagues"))).toBe(false);
  });

  it("replaces sign in with a profile menu and logs out without gating the catalog", async () => {
    const { fetchMock } = mount("/players", true);
    const user = userEvent.setup();
    const accountMenu = await screen.findByRole("button", { name: /Account menu for Arena Fan/ });
    const navigation = within(screen.getByRole("navigation", { name: "Main navigation" }));
    expect(navigation.getByRole("link", { name: "Leagues" })).toBeVisible();
    await user.click(accountMenu);
    expect(screen.getByText("@arenafan")).toBeInTheDocument();
    await user.click(screen.getByRole("menuitem", { name: /Sign out/ }));
    await waitFor(() =>
      expect(
        screen.getByRole("link", { name: /Sign in with Discord/ }),
      ).toBeInTheDocument(),
    );
    expect(fetchMock).toHaveBeenCalledWith(
      "/auth/logout",
      expect.objectContaining({ method: "POST", credentials: "include" }),
    );
    expect(navigation.queryByRole("link", { name: "Leagues" })).toBeNull();
    expect(
      screen.getAllByRole("button", { name: /Player profile/ }),
    ).toHaveLength(16);
  });

  it("redirects an already signed-in visitor away from login", async () => {
    mount("/login", true);
    expect(
      await screen.findByRole("heading", {
        name: /Your roster. Their moment./,
      }),
    ).toBeInTheDocument();
  });

  it("only shows a failed session check when the visitor goes to sign in", async () => {
    const user = userEvent.setup();
    vi.stubGlobal("fetch", vi.fn(async (input: RequestInfo | URL) => {
      if (String(input) === "/api/players") return Response.json(players);
      throw new Error("auth service offline");
    }));
    render(
      <MemoryRouter initialEntries={["/"]}>
        <AuthProvider>
          <App />
        </AuthProvider>
      </MemoryRouter>,
    );
    await screen.findByRole("link", { name: /Sign in with Discord/ });
    expect(screen.queryByRole("alert")).toBeNull();
    await user.click(screen.getByRole("link", { name: /Explore the players/ }));
    expect(
      screen.getAllByRole("button", { name: /Player profile/ }),
    ).toHaveLength(16);
    expect(screen.queryByRole("alert")).toBeNull();
    await user.click(screen.getByRole("link", { name: /Sign in with Discord/ }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "We couldn’t reach the login service",
    );
    expect(
      screen.getByRole("button", { name: "Try again" }),
    ).toBeInTheDocument();
  });
});

describe("league creation", () => {
  it("trims the invite, waits for confirmation, and adds the joined league", async () => {
    const path = "/api/leagues/join-by-invite";
    const user = userEvent.setup();
    const { fetchMock } = mount("/leagues", true);
    const fetchOther = fetchMock.getMockImplementation()!;
    let finishJoin: (response: Response) => void = () => {};
    const pendingJoin = new Promise<Response>((resolve) => { finishJoin = resolve; });
    fetchMock.mockImplementation((input, init) => String(input) === path ? pendingJoin : fetchOther(input, init));

    const panel = within(await screen.findByRole("region", { name: "Join a private league" }));
    const code = panel.getByRole("textbox", { name: "Invite code" });
    const join = panel.getByRole("button", { name: "Join" });
    expect(join).toBeDisabled();
    await user.type(code, "  DemoCode  ");
    await user.click(join);
    expect(panel.getByRole("button", { name: "Joining…" })).toBeDisabled();
    expect(fetchMock).toHaveBeenCalledWith(path, expect.objectContaining({
      method: "POST",
      body: JSON.stringify({ inviteCode: "DemoCode" }),
    }));

    finishJoin(Response.json({ id: "44", name: "Private test league", maxMembers: 8, memberCount: 2 }));
    const joined = within(screen.getByRole("region", { name: "Your leagues" }));
    expect(await joined.findByRole("heading", { name: "Private test league" })).toBeVisible();
    expect(code).toHaveValue("");
  });

  it.each([
    [404, "Invalid invite code."],
    [409, "This league is full."],
  ])("keeps the invite code and shows the error for response %s", async (status, error) => {
    const path = "/api/leagues/join-by-invite";
    const user = userEvent.setup();
    const { fetchMock } = mount("/leagues", true);
    const fetchOther = fetchMock.getMockImplementation()!;
    fetchMock.mockImplementation(async (input, init) => String(input) === path
      ? Response.json({ error }, { status })
      : fetchOther(input, init));

    const panel = within(await screen.findByRole("region", { name: "Join a private league" }));
    const code = panel.getByRole("textbox", { name: "Invite code" });
    await user.type(code, "TryThis");
    await user.click(panel.getByRole("button", { name: "Join" }));

    expect(await panel.findByRole("alert")).toHaveTextContent(error);
    expect(code).toHaveValue("TryThis");
    expect(panel.getByRole("button", { name: "Join" })).toBeEnabled();
  });

  it("creates a league with its first member and reloads the account list", async () => {
    const persistedLeagues: TestLeague[] = [];
    const { fetchMock, unmount } = mount("/leagues", true, persistedLeagues);
    const user = userEvent.setup();

    await screen.findByRole("heading", { name: "My leagues" });
    expect(screen.getByRole("checkbox", { name: "Private league" })).not.toBeChecked();
    await user.type(screen.getByLabelText("League name"), "Crown Club");
    await user.type(screen.getByLabelText("Member limit"), "6");
    await user.click(screen.getByRole("button", { name: "Create league" }));

    expect(await screen.findByText("Crown Club created.")).toBeInTheDocument();
    expect(screen.getByText("1 of 6 members")).toBeInTheDocument();

    const post = fetchMock.mock.calls.find(
      ([url, init]) => String(url) === "/api/leagues" && init?.method === "POST",
    );
    expect(post).toBeDefined();
    expect(JSON.parse(String(post?.[1]?.body))).toEqual({
      name: "Crown Club",
      maxMembers: 6,
    });

    unmount();
    const reloaded = mount("/leagues", true, persistedLeagues);
    expect(await screen.findByText("1 of 6 members")).toBeInTheDocument();
    expect(
      reloaded.fetchMock.mock.calls.filter(
        ([url, init]) => String(url) === "/api/leagues" && !init?.method,
      ),
    ).toHaveLength(1);
  });

  it("creates a private league and copies the invite code returned by the server", async () => {
    const user = userEvent.setup();
    const createdLeagues: TestLeague[] = [];
    const { fetchMock, unmount } = mount("/leagues", true, createdLeagues);
    const clipboard = vi.spyOn(navigator.clipboard, "writeText").mockResolvedValue(undefined);

    await user.type(await screen.findByRole("textbox", { name: "League name" }), "Private test league");
    await user.type(screen.getByRole("spinbutton", { name: "Member limit" }), "4");
    await user.click(screen.getByRole("checkbox", { name: "Private league" }));
    await user.click(screen.getByRole("button", { name: "Create league" }));

    expect(fetchMock).toHaveBeenCalledWith("/api/leagues", expect.objectContaining({
      method: "POST",
      body: JSON.stringify({ name: "Private test league", maxMembers: 4, isPrivate: true }),
    }));
    expect(await screen.findByText("OWNER-CODE")).toBeVisible();
    await user.click(screen.getByRole("button", { name: "Copy code for Private test league" }));
    expect(clipboard).toHaveBeenCalledWith("OWNER-CODE");
    expect(await screen.findByText("Invite code copied.")).toBeVisible();

    unmount();
    mount("/leagues", true, createdLeagues);
    expect(await screen.findByText("OWNER-CODE")).toBeVisible();
    clipboard.mockRestore();
  });

  it("joins a public league and shows the membership after reloading", async () => {
    const persistedLeagues: TestLeague[] = [];
    const publicLeagues = [
      { id: "43", name: "Open Arena", maxMembers: 4, memberCount: 2 },
    ];
    const { fetchMock, unmount } = mount(
      "/leagues",
      true,
      persistedLeagues,
      publicLeagues,
    );
    const user = userEvent.setup();

    await screen.findByRole("heading", { name: "Explore public leagues" });
    await user.click(await screen.findByRole("button", { name: "Join Open Arena" }));

    expect(await screen.findByText("Open Arena joined.")).toBeInTheDocument();
    expect(screen.getByText("3 of 4 members")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Join Open Arena" }),
    ).not.toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/leagues/43/join",
      expect.objectContaining({ method: "POST", credentials: "include" }),
    );

    unmount();
    mount("/leagues", true, persistedLeagues, publicLeagues);
    expect(await screen.findByText("3 of 4 members")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Join Open Arena" }),
    ).not.toBeInTheDocument();
  });
});

describe("league standings", () => {
  it("opens the standings for the selected league and returns to My Leagues", async () => {
    const user = userEvent.setup();
    mount("/leagues", true, [
      { id: "1", name: "Crown Club", maxMembers: 8, memberCount: 4 },
      { id: "2", name: "Friendly Battles", maxMembers: 6, memberCount: 3 },
    ]);

    await user.click(await screen.findByRole("link", { name: "Standings for Friendly Battles" }));
    expect(await screen.findByRole("heading", { name: "Friendly Battles standings" })).toBeVisible();
    const table = await screen.findByRole("table", { name: "Friendly Battles standings" });
    expect(within(table).getByRole("columnheader", { name: "Points" })).toBeVisible();
    expect(within(table).getByText("No scores yet.")).toBeVisible();
    expect(within(table).getAllByRole("row")).toHaveLength(2);
    await user.click(screen.getByRole("link", { name: "Back to leagues" }));
    expect(await screen.findByRole("heading", { name: "My leagues" })).toBeVisible();
  });

  it("shows saved-roster replay points from the backend", async () => {
    const { fetchMock } = mount("/leagues/1/standings", true, [
      { id: "1", name: "Crown Club", maxMembers: 8, memberCount: 2 },
    ]);
    const fetchOther = fetchMock.getMockImplementation()!;
    fetchMock.mockImplementation(async (input, init) => String(input) === "/api/leagues/1/world-finals-replay"
      ? Response.json([{ teamId: "11", teamName: "Crown Club — Arena Fan", position: 1, points: 90, isYourTeam: true }])
      : fetchOther(input, init));

    const table = await screen.findByRole("table", { name: "Crown Club standings" });
    expect(within(table).getByRole("row", { name: /1.*Arena Fan.*Your team.*90/ })).toBeVisible();
    expect(screen.getByText(/Points use current saved rosters/)).toBeVisible();
  });

  it("redirects signed-out visitors to sign in", async () => {
    const { fetchMock } = mount("/leagues/1/standings");
    expect(await screen.findByRole("link", { name: /Continue with Discord/ })).toBeVisible();
    expect(fetchMock.mock.calls.some(([input]) => String(input).startsWith("/api/leagues"))).toBe(false);
  });

  it("requires membership to open the standings directly", async () => {
    mount("/leagues/1/standings", true);
    expect(await screen.findByRole("alert")).toHaveTextContent("Join this league to see its standings.");
  });

});

describe("league team builder", () => {
  it("caps the roster at four players and lets a new player replace a pick", async () => {
    const user = userEvent.setup();
    mount("/leagues/42/team", true, [
      { id: "42", name: "Test League", maxMembers: 8, memberCount: 3 },
    ]);
    const roster = await screen.findByRole("region", { name: "Test League roster" });
    const picks = within(roster);
    for (const name of ["Pedro", "Mugi", "Clown", "SandBox"]) {
      await user.click(screen.getByRole("button", { name: `Add ${name} to team` }));
    }
    expect(picks.getAllByRole("button", { name: /^Remove/ })).toHaveLength(4);
    expect(roster.querySelectorAll(".team-roster-slot")).toHaveLength(0);
    const woo = screen.getByRole("button", { name: "Woo" });
    expect(woo).toHaveAttribute("aria-disabled", "true");
    expect(woo).toHaveAttribute("draggable", "false");
    fireEvent.click(woo);
    fireEvent.drop(roster, {
      dataTransfer: { types: ["application/x-royale-fantasy-player"], getData: () => "woo" },
    });
    expect(picks.getAllByRole("button", { name: /^Remove/ })).toHaveLength(4);
    await user.click(picks.getByRole("button", { name: "Remove Pedro from team" }));
    await user.click(screen.getByRole("button", { name: "Add Woo to team" }));
    expect(picks.getByRole("button", { name: "Remove Woo from team" })).toBeVisible();
    expect(picks.getAllByRole("button", { name: /^Remove/ })).toHaveLength(4);
  });

  it("saves via the API and loads each league's own roster after remounting", async () => {
    const user = userEvent.setup();
    const leagues: TestLeague[] = [];
    const savedRosters = new Map<string, string[]>();
    const { fetchMock, unmount } = mount("/leagues", true, leagues, [
      { id: "1", name: "Crown Club", maxMembers: 8, memberCount: 3 },
      { id: "2", name: "Friendly Battles", maxMembers: 6, memberCount: 2 },
    ], savedRosters);

    await user.click(await screen.findByRole("button", { name: "Join Crown Club" }));
    await user.click(await screen.findByRole("link", { name: "Build your team in Crown Club" }));
    expect(await screen.findByRole("heading", { name: "Crown Club roster" })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Add Pedro to team" }));
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByRole("button", { name: "Edit" })).toBeEnabled();
    expect(fetchMock).toHaveBeenCalledWith("/api/leagues/1/roster", expect.objectContaining({
      method: "PUT",
      body: JSON.stringify({ playerIds: ["pedro"] }),
    }));

    await user.click(screen.getByRole("link", { name: "Back to leagues" }));
    await user.click(await screen.findByRole("button", { name: "Join Friendly Battles" }));
    await user.click(await screen.findByRole("link", { name: "Build your team in Friendly Battles" }));
    const friendRoster = within(await screen.findByRole("region", { name: "Friendly Battles roster" }));
    expect(friendRoster.getByRole("button", { name: "Save" })).toBeDisabled();
    await user.click(screen.getByRole("button", { name: "Add Mugi to team" }));
    await user.click(friendRoster.getByRole("button", { name: "Save" }));
    expect(await friendRoster.findByRole("button", { name: "Edit" })).toBeEnabled();

    unmount();
    mount("/leagues/1/team", true, leagues, [], savedRosters);
    const crownRoster = within(await screen.findByRole("region", { name: "Crown Club roster" }));
    expect(crownRoster.getByRole("button", { name: "Edit" })).toBeEnabled();
    expect(crownRoster.getByText("Pedro")).toBeInTheDocument();
    expect(crownRoster.queryByText("Mugi")).toBeNull();
  });

  it("keeps edits when the server rejects a save", async () => {
    const user = userEvent.setup();
    const { fetchMock } = mount("/leagues/42/team", true, [
      { id: "42", name: "Test League", maxMembers: 8, memberCount: 3 },
    ]);
    await user.click(await screen.findByRole("button", { name: "Add Pedro to team" }));
    fetchMock.mockResolvedValueOnce(Response.json({ error: "Player not available" }, { status: 400 }));

    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Player not available");
    expect(screen.getByRole("button", { name: "Remove Pedro from team" })).toBeEnabled();
    expect(screen.getByRole("button", { name: "Save" })).toBeEnabled();
  });

  it("blocks editing when loading fails and lets the user retry", async () => {
    const user = userEvent.setup();
    const { fetchMock } = mount("/leagues/42/team", true, [
      { id: "42", name: "Test League", maxMembers: 8, memberCount: 3 },
    ], [], new Map([["42", ["pedro"]]]));
    const fetch = fetchMock.getMockImplementation()!;
    fetchMock.mockImplementation(async (input, init) => {
      if (String(input) === "/api/leagues/42/roster") {
        fetchMock.mockImplementation(fetch);
        return new Response(null, { status: 500 });
      }
      return fetch(input, init);
    });

    expect(await screen.findByRole("alert")).toHaveTextContent("Couldn’t load your roster");
    expect(screen.queryByRole("button", { name: "Save" })).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Retry" }));
    const roster = within(await screen.findByRole("region", { name: "Test League roster" }));
    expect(roster.getByText("Pedro")).toBeVisible();
    expect(roster.getByRole("button", { name: "Edit" })).toBeEnabled();
  });

  it("does not open the builder for a league the user has not joined", async () => {
    mount("/leagues/42/team", true);
    expect(await screen.findByText("Join this league before building a team.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
  });
});
