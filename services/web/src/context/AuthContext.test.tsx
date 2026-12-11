import React from "react";
import { render, screen, waitFor } from "@testing-library/react";
import { AuthProvider, useAuth } from "./AuthContext";
import { UserService } from "../services/api";

jest.mock("../services/api", () => ({
  UserService: { getUserEvents: jest.fn() },
}));

const mockedGetUserEvents = UserService.getUserEvents as jest.MockedFunction<typeof UserService.getUserEvents>;

function WhoAmI() {
  const { user } = useAuth();
  return <span data-testid="who">{user ? user.id : "nobody"}</span>;
}

describe("AuthProvider (#646)", () => {
  const savedUser = {
    id: "u-1", name: "Ana", email: "ana@example.com", role: "participant",
    joinedEventIDs: [], createdEventIDs: [],
  };

  beforeEach(() => {
    // login() saves the user through useLocalStorage, which JSON-encodes the already encoded user
    localStorage.setItem("openparallax_user", JSON.stringify(JSON.stringify(savedUser)));
    localStorage.setItem("openparallax_token", "jwt-token");
    mockedGetUserEvents.mockResolvedValue([]);
  });

  afterEach(() => {
    localStorage.clear();
    jest.restoreAllMocks();
    jest.clearAllMocks();
  });

  it("[646-AC-01] restoring the saved session writes no personal data to the console", async () => {
    const log = jest.spyOn(console, "log").mockImplementation(() => undefined);
    const info = jest.spyOn(console, "info").mockImplementation(() => undefined);
    const warn = jest.spyOn(console, "warn").mockImplementation(() => undefined);

    render(
      <AuthProvider>
        <WhoAmI />
      </AuthProvider>
    );
    await waitFor(() => expect(screen.getByTestId("who")).toHaveTextContent("u-1"));
    await waitFor(() => expect(mockedGetUserEvents).toHaveBeenCalledWith("u-1"));

    const written = [...log.mock.calls, ...info.mock.calls, ...warn.mock.calls]
      .map((args) => args.map((a) => (typeof a === "string" ? a : JSON.stringify(a))).join(" "))
      .join("\n");
    expect(written).not.toContain("ana@example.com");
    expect(written).not.toContain("Ana");
    expect(written).not.toContain("jwt-token");
  });
});
