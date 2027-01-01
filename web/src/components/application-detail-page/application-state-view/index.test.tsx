import userEvent from "@testing-library/user-event";
import { UI_TEXT_REFRESH } from "~/constants/ui-text";
import { dummyApplication } from "~/__fixtures__/dummy-application";
import { render, screen } from "~~/test-utils";
import { ApplicationStateView } from ".";

it("shows refresh button if live state fetching has error", async () => {
  const mockFn = jest.fn();
  render(
    <ApplicationStateView
      app={dummyApplication}
      hasError={true}
      refetchLiveState={mockFn}
    />
  );

  expect(
    screen.getByText("It was unable to fetch the latest state of application.")
  ).toBeInTheDocument();
  expect(
    screen.getByRole("button", { name: UI_TEXT_REFRESH })
  ).toBeInTheDocument();
  await userEvent.click(screen.getByRole("button", { name: UI_TEXT_REFRESH }));
  expect(mockFn).toHaveBeenCalledTimes(1);
});

it("shows not available yet message when live state is null", () => {
  render(
    <ApplicationStateView
      app={dummyApplication}
      hasError={false}
      liveState={null}
    />
  );

  expect(
    screen.getByText("Live state is not available yet.")
  ).toBeInTheDocument();
  expect(
    screen.queryByRole("button", { name: UI_TEXT_REFRESH })
  ).not.toBeInTheDocument();
});

it("shows loading indicator when live state is undefined", () => {
  render(
    <ApplicationStateView
      app={dummyApplication}
      hasError={false}
      liveState={undefined}
    />
  );

  expect(screen.getByRole("progressbar")).toBeInTheDocument();
});
