import userEvent from "@testing-library/user-event";
import { setupServer } from "msw/node";
import {
  destroyIntersectionMocking,
  mockAllIsIntersecting,
  resetIntersectionMocking,
  setupIntersectionMocking,
} from "react-intersection-observer/test-utils";
import {
  ListEventsRequest,
  ListEventsResponse,
} from "pipecd/web/api_client/service_pb";
import { Event, EventStatus } from "pipecd/web/model/event_pb";
import { UI_TEXT_MORE } from "~/constants/ui-text";
import { createHandler } from "~/mocks/create-handler";
import { MemoryRouter, render, screen } from "~~/test-utils";
import { EventIndexPage } from ".";

const createProtoEvent = (index: number, createdAt: number): Event => {
  const ev = new Event();
  ev.setId(`event-${index}`);
  ev.setName(`event-name-${index}`);
  ev.setProjectId("project-1");
  ev.setEventKey(`key-${index}`);
  ev.setStatus(EventStatus.EVENT_SUCCESS);
  ev.setStatusDescription(`description-${index}`);
  ev.setCreatedAt(createdAt);
  ev.setUpdatedAt(createdAt);
  return ev;
};

const server = setupServer();

beforeAll(() => {
  server.listen();
  setupIntersectionMocking(jest.fn);
});

afterEach(() => {
  server.resetHandlers();
  resetIntersectionMocking();
});

afterAll(() => {
  server.close();
  destroyIntersectionMocking();
});

describe("EventIndexPage", () => {
  test("shows MORE button when a page after the first has fewer items than pageSize", async () => {
    const requests: ListEventsRequest.AsObject[] = [];
    server.use(
      createHandler<ListEventsResponse>("/ListEvents", (reqData) => {
        const req = ListEventsRequest.deserializeBinary(reqData).toObject();
        requests.push(req);

        const resp = new ListEventsResponse();
        if (requests.length === 1) {
          const firstPageEvents = Array.from({ length: 50 }, (_, i) =>
            createProtoEvent(i, 1700000000 - i)
          );
          resp.setEventsList(firstPageEvents);
          resp.setCursor("cursor-page-2");
          return resp;
        }
        if (requests.length === 2) {
          resp.setEventsList([createProtoEvent(50, 1699999000)]);
          resp.setCursor("");
          return resp;
        }

        resp.setEventsList([createProtoEvent(51, 1697000000)]);
        resp.setCursor("");
        return resp;
      })
    );

    render(
      <MemoryRouter>
        <EventIndexPage />
      </MemoryRouter>
    );

    // MORE button should not render while the initial query is still pending.
    expect(
      screen.queryByRole("button", { name: UI_TEXT_MORE })
    ).not.toBeInTheDocument();

    expect(await screen.findByText("event-name-0")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: UI_TEXT_MORE })
    ).not.toBeInTheDocument();

    // Trigger infinite scroll to load the second page (< 30 events -> last page hasMore is false).
    mockAllIsIntersecting(true);
    expect(await screen.findByText("event-name-50")).toBeInTheDocument();

    const moreButton = await screen.findByRole("button", {
      name: UI_TEXT_MORE,
    });
    expect(moreButton).toBeInTheDocument();

    await userEvent.click(moreButton);
    expect(await screen.findByText("event-name-51")).toBeInTheDocument();
    expect(requests.length).toBe(3);
    expect(requests[2].pageMinUpdatedAt).toBeLessThan(
      requests[1].pageMinUpdatedAt
    );
  });
});
