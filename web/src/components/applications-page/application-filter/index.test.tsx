import userEvent from "@testing-library/user-event";
import { ListApplicationsResponse } from "pipecd/web/api_client/service_pb";
import { UI_TEXT_CLEAR } from "~/constants/ui-text";
import { ApplicationKind, ApplicationSyncStatus } from "~/types/applications";
import {
  createApplicationFromObject,
  dummyApplication,
} from "~/__fixtures__/dummy-application";
import { render, screen } from "~~/test-utils";
import { ApplicationFilter } from ".";
import { createHandler } from "~/mocks/create-handler";
import { server } from "~/mocks/server";

beforeAll(() => {
  server.listen();
});

afterEach(() => {
  server.resetHandlers();
});

afterAll(() => {
  server.close();
});

test("Change filter values", async () => {
  const onChange = jest.fn();
  render(
    <ApplicationFilter
      onChange={onChange}
      onClear={() => null}
      options={{}}
      applications={[]}
    />
  );

  await userEvent.type(
    screen.getByRole("combobox", { name: "Application Name" }),
    dummyApplication.name
  );
  await userEvent.click(
    await screen.findByRole("option", { name: dummyApplication.name })
  );

  expect(onChange).toHaveBeenCalledWith({ name: dummyApplication.name });
  onChange.mockClear();

  await userEvent.click(screen.getByRole("combobox", { name: /kind/i }));
  await userEvent.click(screen.getByRole("option", { name: /kubernetes/i }));

  expect(onChange).toHaveBeenCalledWith({ kind: ApplicationKind.KUBERNETES });
  onChange.mockClear();

  await userEvent.click(screen.getByRole("combobox", { name: /sync status/i }));
  await userEvent.click(screen.getByRole("option", { name: /synced/i }));

  expect(onChange).toHaveBeenCalledWith({
    syncStatus: ApplicationSyncStatus.SYNCED,
  });
  onChange.mockClear();

  await userEvent.click(
    screen.getByRole("combobox", { name: /active status/i })
  );
  await userEvent.click(screen.getByRole("option", { name: /enabled/i }));

  expect(onChange).toHaveBeenCalledWith({ activeStatus: "enabled" });
  onChange.mockClear();
});

test("Click clear filter", async () => {
  const onClear = jest.fn();
  render(
    <ApplicationFilter
      onChange={() => null}
      onClear={onClear}
      options={{}}
      applications={[]}
    />
  );

  await userEvent.click(screen.getByRole("button", { name: UI_TEXT_CLEAR }));

  expect(onClear).toHaveBeenCalled();
});

test("Preserves label options across typing and selection", async () => {
  const onChange = jest.fn();
  const appWithLabels = {
    ...dummyApplication,
    labelsMap: [
      ["env", "prod"],
      ["team", "platform"],
    ] as Array<[string, string]>,
  };

  render(
    <ApplicationFilter
      onChange={onChange}
      onClear={() => null}
      options={{}}
      applications={[appWithLabels]}
    />
  );

  const labelInput = screen.getByRole("combobox", { name: "Labels" });
  await userEvent.type(labelInput, "region:us{enter}");
  expect(onChange).toHaveBeenCalledWith({ labels: ["region:us"] });
  onChange.mockClear();

  await userEvent.click(labelInput);
  expect(
    await screen.findByRole("option", { name: "env:prod" })
  ).toBeInTheDocument();
  expect(
    screen.getByRole("option", { name: "team:platform" })
  ).toBeInTheDocument();

  await userEvent.click(screen.getByRole("option", { name: "env:prod" }));
  expect(onChange).toHaveBeenCalledWith({ labels: ["region:us", "env:prod"] });
  onChange.mockClear();

  await userEvent.click(labelInput);
  expect(
    await screen.findByRole("option", { name: "team:platform" })
  ).toBeInTheDocument();

  await userEvent.click(screen.getByRole("option", { name: "team:platform" }));
  expect(onChange).toHaveBeenCalledWith({
    labels: ["region:us", "env:prod", "team:platform"],
  });
});

test("Syncs selected label chips when options.labels is cleared", () => {
  const { rerender } = render(
    <ApplicationFilter
      onChange={() => null}
      onClear={() => null}
      options={{ labels: ["env:prod"] }}
      applications={[]}
    />
  );

  expect(screen.getByText("env:prod")).toBeInTheDocument();

  rerender(
    <ApplicationFilter
      onChange={() => null}
      onClear={() => null}
      options={{}}
      applications={[]}
    />
  );

  expect(screen.queryByText("env:prod")).not.toBeInTheDocument();
});

test("Retains unfiltered label options when filtered applications shrink", async () => {
  const appWithRegion = {
    ...dummyApplication,
    id: "app-region",
    name: "AppRegion",
    labelsMap: [["region", "us"]] as Array<[string, string]>,
  };
  const appWithTeam = {
    ...dummyApplication,
    id: "app-team",
    name: "AppTeam",
    labelsMap: [["team", "platform"]] as Array<[string, string]>,
  };

  server.use(
    createHandler<ListApplicationsResponse>("/ListApplications", () => {
      const response = new ListApplicationsResponse();
      const regionApp = createApplicationFromObject(appWithRegion);
      regionApp.getLabelsMap().set("region", "us");
      const teamApp = createApplicationFromObject(appWithTeam);
      teamApp.getLabelsMap().set("team", "platform");
      response.setApplicationsList([regionApp, teamApp]);
      return response;
    })
  );

  const onChange = jest.fn();
  const { rerender } = render(
    <ApplicationFilter
      onChange={onChange}
      onClear={() => null}
      options={{}}
      applications={[appWithRegion, appWithTeam]}
    />
  );

  const labelInput = screen.getByRole("combobox", { name: "Labels" });
  await userEvent.click(labelInput);
  await userEvent.click(
    await screen.findByRole("option", { name: "region:us" })
  );
  expect(onChange).toHaveBeenCalledWith({ labels: ["region:us"] });

  // Simulate parent passing only the filtered subset after the label filter updates.
  rerender(
    <ApplicationFilter
      onChange={onChange}
      onClear={() => null}
      options={{ labels: ["region:us"] }}
      applications={[appWithRegion]}
    />
  );

  await userEvent.click(labelInput);
  expect(
    await screen.findByRole("option", { name: "team:platform" })
  ).toBeInTheDocument();
});
