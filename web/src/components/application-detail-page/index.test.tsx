import { StatusCode } from "grpc-web";
import { MemoryRouter, render, screen, waitFor } from "~~/test-utils";
import { ApplicationDetailPage } from ".";
import { server } from "~/mocks/server";
import { createHandlerWithError } from "~/mocks/create-handler";
import { liveStateHandlers } from "~/mocks/services/live-state";
import { dummyApplication } from "~/__fixtures__/dummy-application";
import { Routes as ReactRoutes } from "react-router-dom";
import { Route } from "react-router-dom";
import { PAGE_PATH_APPLICATIONS } from "~/constants/path";
import userEvent from "@testing-library/user-event";

beforeAll(() => {
  server.listen();
});
afterEach(() => {
  server.resetHandlers();
});
afterAll(() => {
  server.close();
});

const renderPage = (): void => {
  render(
    <MemoryRouter
      initialEntries={[`${PAGE_PATH_APPLICATIONS}/${dummyApplication.id}`]}
      initialIndex={0}
    >
      <ReactRoutes>
        <Route
          path={`${PAGE_PATH_APPLICATIONS}/:applicationId`}
          element={<ApplicationDetailPage />}
        />
      </ReactRoutes>
    </MemoryRouter>
  );
};

describe("ApplicationDetailPage", () => {
  it("should have Icon menu and option disabled, encrypt", async () => {
    server.use();
    renderPage();

    await waitFor(() => {
      expect(screen.getByText(dummyApplication.name)).toBeInTheDocument();
    });

    expect(
      screen.getByRole("button", { name: "Open menu" })
    ).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Open menu" }));
    expect(
      screen.getByRole("menuitem", { name: "Disable" })
    ).toBeInTheDocument();
    expect(
      screen.getByRole("menuitem", { name: "Encrypt Secret" })
    ).toBeInTheDocument();
    expect(
      screen.getByRole("menuitem", { name: "Delete" })
    ).toBeInTheDocument();
  });

  it("treats NotFound live state as not available yet without error toast and keeps polling", async () => {
    server.use(
      createHandlerWithError("/GetApplicationLiveState", StatusCode.NOT_FOUND)
    );
    renderPage();

    await waitFor(() => {
      expect(
        screen.getByText("Live state is not available yet.")
      ).toBeInTheDocument();
    });
    expect(screen.queryByText("Error Message")).not.toBeInTheDocument();
    expect(
      screen.queryByText(
        "It was unable to fetch the latest state of application."
      )
    ).not.toBeInTheDocument();

    server.use(...liveStateHandlers);

    await waitFor(
      () => {
        expect(screen.getByText("Healthy")).toBeInTheDocument();
      },
      { timeout: 6000 }
    );
    expect(
      screen.queryByText("Live state is not available yet.")
    ).not.toBeInTheDocument();
  });

  it("shows error state and toast for non-NotFound live state errors", async () => {
    server.use(
      createHandlerWithError("/GetApplicationLiveState", StatusCode.INTERNAL)
    );
    renderPage();

    await waitFor(() => {
      expect(
        screen.getByText(
          "It was unable to fetch the latest state of application."
        )
      ).toBeInTheDocument();
    });
    expect(screen.getByText("Error Message")).toBeInTheDocument();
  });
});
