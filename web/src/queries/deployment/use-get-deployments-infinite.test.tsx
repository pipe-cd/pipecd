import { act, renderHook, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { FC, PropsWithChildren } from "react";
import { dummyDeployment } from "~/__fixtures__/dummy-deployment";
import { getDeployments } from "~/api/deployments";
import { useGetDeploymentsInfinite } from "./use-get-deployments-infinite";

jest.mock("~/api/deployments");

const mockGetDeployments = jest.mocked(getDeployments);

it.each([50, 35, 0])(
  "loads the next page after an initial page of %i deployments",
  async (deploymentCount) => {
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false, cacheTime: 0 } },
    });
    const wrapper: FC<PropsWithChildren<unknown>> = ({ children }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );
    mockGetDeployments
      .mockResolvedValueOnce({
        deploymentsList: Array(deploymentCount).fill(dummyDeployment),
        cursor: "next-cursor",
      })
      .mockResolvedValueOnce({
        deploymentsList: [dummyDeployment],
        cursor: "older-cursor",
      });

    const { result } = renderHook(() => useGetDeploymentsInfinite({}), {
      wrapper,
    });
    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(result.current.data?.pages[0].hasMore).toBe(deploymentCount === 50);

    const firstRequest = mockGetDeployments.mock.calls[0][0];
    act(() => result.current.fetchNextPage());
    await waitFor(() => expect(result.current.data?.pages).toHaveLength(2));

    expect(mockGetDeployments).toHaveBeenLastCalledWith({
      options: {
        applicationName: "",
        applicationIdsList: [],
        kindsList: [],
        statusesList: [],
        labelsMap: [],
      },
      pageSize: 30,
      cursor: "next-cursor",
      pageMinUpdatedAt:
        firstRequest.pageMinUpdatedAt - (deploymentCount === 50 ? 0 : 2592000),
    });
    expect(result.current.data?.pages[1].deploymentsList).toEqual([
      dummyDeployment,
    ]);
    queryClient.clear();
  }
);
