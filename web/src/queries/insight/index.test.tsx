import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import { setupServer } from "msw/node";
import React from "react";
import { GetInsightDataResponse } from "pipecd/web/api_client/service_pb";
import {
  InsightDataPoint,
  InsightResolution,
  InsightResultType,
  InsightSampleStream,
} from "pipecd/web/model/insight_pb";
import { createHandler } from "~/mocks/create-handler";
import { InsightRange } from "./insight.config";
import { useInsightDeploymentChangeFailureRate } from "./use-insight-deployment-change-failure-rate";
import { useInsightDeploymentChangeFailureRate24h } from "./use-insight-deployment-change-failure-rate-24h";
import { useInsightDeploymentFrequency } from "./use-insight-deployment-frequency";
import { useInsightDeploymentFrequency24h } from "./use-insight-deployment-frequency-24h";

const server = setupServer();

beforeAll(() => server.listen());
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function createWrapper(): React.FC<React.PropsWithChildren<unknown>> {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: {
        retry: false,
      },
    },
  });
  return function Wrapper({ children }) {
    return (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );
  };
}

function mockInsightResponse(
  type: InsightResultType,
  streams: Array<Array<{ timestamp: number; value: number }>>
): void {
  server.use(
    createHandler<GetInsightDataResponse>("/GetInsightData", () => {
      const response = new GetInsightDataResponse();
      response.setUpdatedAt(1);
      response.setType(type);
      response.setVectorList([]);
      response.setMatrixList(
        streams.map((points) => {
          const stream = new InsightSampleStream();
          stream.setDataPointsList(
            points.map(({ timestamp, value }) => {
              const pt = new InsightDataPoint();
              pt.setTimestamp(timestamp);
              pt.setValue(value);
              return pt;
            })
          );
          return stream;
        })
      );
      return response;
    })
  );
}

describe("insight query hooks", () => {
  it("returns empty array when MATRIX response has empty matrixList", async () => {
    mockInsightResponse(InsightResultType.MATRIX, []);

    const wrapper = createWrapper();
    const filter = {
      applicationId: "",
      labels: [],
      range: InsightRange.LAST_1_MONTH,
      resolution: InsightResolution.DAILY,
    };

    const freq = renderHook(() => useInsightDeploymentFrequency(filter), {
      wrapper,
    });
    const cfr = renderHook(
      () => useInsightDeploymentChangeFailureRate(filter),
      { wrapper }
    );
    const freq24h = renderHook(() => useInsightDeploymentFrequency24h(), {
      wrapper,
    });
    const cfr24h = renderHook(
      () => useInsightDeploymentChangeFailureRate24h(),
      {
        wrapper,
      }
    );

    await waitFor(() => {
      expect(freq.result.current.isSuccess).toBe(true);
      expect(cfr.result.current.isSuccess).toBe(true);
      expect(freq24h.result.current.isSuccess).toBe(true);
      expect(cfr24h.result.current.isSuccess).toBe(true);
    });

    expect(freq.result.current.data).toEqual([]);
    expect(cfr.result.current.data).toEqual([]);
    expect(freq24h.result.current.data).toEqual([]);
    expect(cfr24h.result.current.data).toEqual([]);
  });

  it("returns dataPointsList from first MATRIX stream when present", async () => {
    mockInsightResponse(InsightResultType.MATRIX, [
      [{ timestamp: 1700000000, value: 3 }],
    ]);

    const wrapper = createWrapper();
    const filter = {
      applicationId: "app-1",
      labels: ["env:prod"],
      range: InsightRange.LAST_1_MONTH,
      resolution: InsightResolution.DAILY,
    };

    const freq = renderHook(() => useInsightDeploymentFrequency(filter), {
      wrapper,
    });
    const cfr24h = renderHook(
      () => useInsightDeploymentChangeFailureRate24h(),
      {
        wrapper,
      }
    );

    await waitFor(() => {
      expect(freq.result.current.isSuccess).toBe(true);
      expect(cfr24h.result.current.isSuccess).toBe(true);
    });

    expect(freq.result.current.data).toEqual([
      { timestamp: 1700000000 * 1000, value: 3 },
    ]);
    expect(cfr24h.result.current.data).toEqual([
      { timestamp: 1700000000 * 1000, value: 3 },
    ]);
  });

  it("returns empty array when result type is not MATRIX", async () => {
    mockInsightResponse(InsightResultType.VECTOR, []);

    const { result } = renderHook(
      () =>
        useInsightDeploymentFrequency({
          applicationId: "",
          labels: [],
          range: InsightRange.LAST_1_MONTH,
          resolution: InsightResolution.DAILY,
        }),
      { wrapper: createWrapper() }
    );

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(result.current.data).toEqual([]);
  });
});
