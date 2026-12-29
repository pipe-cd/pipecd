import userEvent from "@testing-library/user-event";
import { ReactElement, useState } from "react";
import { Event, EventStatus } from "pipecd/web/model/event_pb";
import { EventFilterOptions } from "~/queries/events/use-get-events-infinite";
import { UI_TEXT_CLEAR } from "~/constants/ui-text";
import { render, screen, within } from "~~/test-utils";
import { EventFilter } from ".";

const makeEvent = (
  id: string,
  name: string,
  labelsMap: Array<[string, string]> = []
): Event.AsObject => ({
  id,
  name,
  data: "",
  projectId: "project-1",
  labelsMap,
  eventKey: `key-${id}`,
  status: EventStatus.EVENT_SUCCESS,
  statusDescription: "",
  contextsMap: [],
  triggerCommitHash: "",
  handledAt: 0,
  createdAt: 1700000000,
  updatedAt: 1700000000,
});

describe("EventFilter", () => {
  const events: Event.AsObject[] = [
    makeEvent("event-1", "deploy-api", [
      ["env", "staging"],
      ["team", "core"],
    ]),
    makeEvent("event-2", "sync-web", [["env", "prod"]]),
  ];

  test("preserves selectable event names while typing and after selection", async () => {
    const onChange = jest.fn();
    render(
      <EventFilter
        events={events}
        options={{}}
        onChange={onChange}
        onClear={() => null}
      />
    );

    const nameInput = screen.getByRole("combobox", { name: "Name" });
    await userEvent.type(nameInput, "dep");

    expect(
      await screen.findByRole("option", { name: "deploy-api" })
    ).toBeInTheDocument();

    await userEvent.click(screen.getByRole("option", { name: "deploy-api" }));
    expect(onChange).toHaveBeenCalledWith({ name: "deploy-api" });

    // Re-open after selection: existing options should still be selectable.
    await userEvent.clear(nameInput);
    await userEvent.type(nameInput, "sync");
    expect(
      await screen.findByRole("option", { name: "sync-web" })
    ).toBeInTheDocument();
  });

  test("supports custom event name input and clears to undefined", async () => {
    const onChange = jest.fn();
    const { rerender } = render(
      <EventFilter
        events={events}
        options={{}}
        onChange={onChange}
        onClear={() => null}
      />
    );

    const nameInput = screen.getByRole("combobox", { name: "Name" });
    await userEvent.type(nameInput, "custom-event{enter}");
    expect(onChange).toHaveBeenCalledWith({ name: "custom-event" });

    onChange.mockClear();
    rerender(
      <EventFilter
        events={events}
        options={{ name: "deploy-api" }}
        onChange={onChange}
        onClear={() => null}
      />
    );

    const nameFieldRoot = nameInput.closest(".MuiAutocomplete-root");
    expect(nameFieldRoot).not.toBeNull();
    const clearButton = within(nameFieldRoot as HTMLElement).getByTitle(
      "Clear"
    );
    await userEvent.click(clearButton);
    expect(onChange).toHaveBeenCalledWith({ name: undefined });
  });

  test("preserves label suggestions while typing and clears selected labels on Clear", async () => {
    const onClearSpy = jest.fn();
    const Wrapper = (): ReactElement => {
      const [options, setOptions] = useState<EventFilterOptions>({});
      return (
        <EventFilter
          events={events}
          options={options}
          onChange={setOptions}
          onClear={() => {
            onClearSpy();
            setOptions({});
          }}
        />
      );
    };

    render(<Wrapper />);

    const labelsInput = screen.getByRole("combobox", { name: "Labels" });
    await userEvent.type(labelsInput, "team:core");
    expect(
      await screen.findByRole("option", { name: "team:core" })
    ).toBeInTheDocument();

    await userEvent.click(screen.getByRole("option", { name: "team:core" }));
    expect(screen.getByText("team:core")).toBeInTheDocument();

    // Existing event labels stay available even after selecting another label.
    await userEvent.type(labelsInput, "env:stag");
    expect(
      await screen.findByRole("option", { name: "env:staging" })
    ).toBeInTheDocument();

    // Clicking the FilterView CLEAR button clears selected label chips.
    await userEvent.click(screen.getByRole("button", { name: UI_TEXT_CLEAR }));
    expect(onClearSpy).toHaveBeenCalled();
    expect(screen.queryByText("team:core")).not.toBeInTheDocument();
  });

  test("retains previously seen names and labels when filtered events shrink", async () => {
    const Wrapper = (): ReactElement => {
      const [options, setOptions] = useState<EventFilterOptions>({});
      const filteredEvents = events.filter((ev) => {
        if (options.name && ev.name !== options.name) return false;
        if (
          options.labels &&
          !options.labels.every((label) =>
            ev.labelsMap.some(([k, v]) => `${k}:${v}` === label)
          )
        ) {
          return false;
        }
        return true;
      });
      return (
        <EventFilter
          events={filteredEvents}
          options={options}
          onChange={setOptions}
          onClear={() => setOptions({})}
        />
      );
    };

    render(<Wrapper />);

    const labelsInput = screen.getByRole("combobox", { name: "Labels" });
    await userEvent.type(labelsInput, "team:core");
    await userEvent.click(
      await screen.findByRole("option", { name: "team:core" })
    );

    // Filtered events now exclude event-2 ("sync-web", "env:prod"),
    // but both suggestions remain selectable for subsequent filter updates.
    await userEvent.type(labelsInput, "env:prod");
    expect(
      await screen.findByRole("option", { name: "env:prod" })
    ).toBeInTheDocument();

    const nameInput = screen.getByRole("combobox", { name: "Name" });
    await userEvent.type(nameInput, "sync");
    expect(
      await screen.findByRole("option", { name: "sync-web" })
    ).toBeInTheDocument();
  });
});
