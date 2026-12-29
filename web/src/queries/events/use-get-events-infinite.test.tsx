import { act, renderHook, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { Event } from "pipecd/web/model/event_pb";
import { FC, PropsWithChildren } from "react";
import { getEvents } from "~/api/events";
import { useGetEventsInfinite } from "./use-get-events-infinite";

jest.mock("~/api/events");

const mockGetEvents = jest.mocked(getEvents);
const dummyEvent = {
  id: "event-1",
  name: "event",
  data: "v1",
  projectId: "project-1",
  eventKey: "event:v1",
  labelsMap: [],
  contextsMap: [],
  status: 0,
  statusDescription: "",
  createdAt: 1700000000,
  updatedAt: 1700000000,
  handledAt: 0,
  triggerCommitHash: "",
} as Event.AsObject;

it.each([50, 35, 0])(
  "loads the next page after an initial page of %i events",
  async (eventCount) => {
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false, cacheTime: 0 } },
    });
    const wrapper: FC<PropsWithChildren<unknown>> = ({ children }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );
    mockGetEvents
      .mockResolvedValueOnce({
        eventsList: Array(eventCount).fill(dummyEvent),
        cursor: "next-cursor",
      })
      .mockResolvedValueOnce({
        eventsList: [dummyEvent],
        cursor: "older-cursor",
      });

    const { result } = renderHook(() => useGetEventsInfinite({}), {
      wrapper,
    });
    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(result.current.data?.pages[0].hasMore).toBe(eventCount === 50);

    const firstRequest = mockGetEvents.mock.calls[0][0];
    act(() => result.current.fetchNextPage());
    await waitFor(() => expect(result.current.data?.pages).toHaveLength(2));

    expect(mockGetEvents).toHaveBeenLastCalledWith({
      options: {
        name: "",
        statusesList: [],
        labelsMap: [],
      },
      pageSize: 30,
      cursor: "next-cursor",
      pageMinUpdatedAt:
        firstRequest.pageMinUpdatedAt - (eventCount === 50 ? 0 : 2592000),
    });
    expect(result.current.data?.pages[1].eventsList).toEqual([dummyEvent]);
    queryClient.clear();
  }
);
