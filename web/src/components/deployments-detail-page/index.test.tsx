import { Link, Route, Routes } from "react-router-dom";
import {
  GetDeploymentResponse,
  GetStageLogResponse,
} from "pipecd/web/api_client/service_pb";
import { createHandler } from "~/mocks/create-handler";
import { server } from "~/mocks/server";
import {
  createDeploymentFromObject,
  dummyDeployment,
} from "~/__fixtures__/dummy-deployment";
import { createPipelineStage } from "~/__fixtures__/dummy-pipeline";
import { createLogBlockFromObject } from "~/__fixtures__/dummy-stage-log";
import { Deployment, DeploymentStatus, StageStatus } from "~/types/deployment";
import { LogSeverity } from "~~/model/logblock_pb";
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
  MemoryRouter,
} from "~~/test-utils";
import { DeploymentDetailPage } from ".";

Element.prototype.scrollIntoView = jest.fn();

beforeAll(() => {
  server.listen();
});

afterEach(() => {
  jest.restoreAllMocks();
  server.resetHandlers();
});

afterAll(() => {
  server.close();
});

const makeRunningDeployment = (
  id: string,
  stages: Deployment.AsObject["stagesList"],
  updatedAt: number,
  status: DeploymentStatus = DeploymentStatus.DEPLOYMENT_RUNNING,
  statusReason = `poll-at-${updatedAt}`
): Deployment.AsObject => ({
  ...dummyDeployment,
  id,
  status,
  statusReason,
  stagesList: stages,
  updatedAt,
  completedAt: 0,
});

const setupPollingHandlers = (
  getDeployment: () => Deployment.AsObject
): {
  getPollCount: () => number;
  triggerDeploymentPoll: (expectedStatusReason: string) => Promise<void>;
} => {
  let polls = 0;
  const realSetInterval = global.setInterval.bind(global);
  const realClearInterval = global.clearInterval.bind(global);
  const pollCallbacks = new Map<unknown, () => void>();
  jest.spyOn(global, "setInterval").mockImplementation(((
    handler: (...args: unknown[]) => void,
    timeout?: number,
    ...args: unknown[]
  ) => {
    const id = realSetInterval(handler, timeout, ...args);
    if (timeout === 4000 && typeof handler === "function") {
      pollCallbacks.set(id, () => handler(...args));
    }
    return id;
  }) as typeof setInterval);
  jest.spyOn(global, "clearInterval").mockImplementation(((id?: unknown) => {
    if (id !== undefined) {
      pollCallbacks.delete(id);
    }
    realClearInterval(id as Parameters<typeof clearInterval>[0]);
  }) as typeof clearInterval);

  server.use(
    createHandler<GetDeploymentResponse>("/GetDeployment", () => {
      polls += 1;
      const response = new GetDeploymentResponse();
      response.setDeployment(createDeploymentFromObject(getDeployment()));
      return response;
    }),
    createHandler<GetStageLogResponse>("/GetStageLog", (requestData) => {
      const text = new TextDecoder().decode(requestData);
      const response = new GetStageLogResponse();
      response.setBlocksList([
        createLogBlockFromObject({
          index: 0,
          log: `log-for:${text}`,
          severity: LogSeverity.INFO,
          createdAt: 0,
        }),
      ]);
      response.setCompleted(false);
      return response;
    })
  );

  return {
    getPollCount: () => polls,
    triggerDeploymentPoll: async (expectedStatusReason: string) => {
      const before = polls;
      await waitFor(() => {
        expect(pollCallbacks.size).toBeGreaterThan(0);
      });
      const activeCallbacks = Array.from(pollCallbacks.values());
      await act(async () => {
        activeCallbacks.forEach((cb) => cb());
      });
      await waitFor(() => {
        expect(polls).toBeGreaterThan(before);
      });
      await screen.findByText(expectedStatusReason);
    },
  };
};

const renderPage = (initialEntry: string): ReturnType<typeof render> =>
  render(
    <MemoryRouter initialEntries={[initialEntry]} initialIndex={0}>
      <Routes>
        <Route
          path="/deployments/:deploymentId"
          element={<DeploymentDetailPage />}
        />
      </Routes>
    </MemoryRouter>
  );

describe("DeploymentDetailPage", () => {
  test("fetch a deployment data and show that data", async () => {
    const { getByText } = renderPage(`/deployments/${dummyDeployment.id}`);

    await waitFor(() => getByText("SUCCESS"));
  });

  test("preserves manually selected stage across live polling and stage progression", async () => {
    const stage1 = createPipelineStage({
      index: 0,
      name: "K8S_CANARY_ROLLOUT",
      requiresList: [],
      status: StageStatus.STAGE_SUCCESS,
    });
    const stage2 = createPipelineStage({
      index: 1,
      name: "K8S_TRAFFIC_ROUTING",
      requiresList: [stage1.id],
      status: StageStatus.STAGE_RUNNING,
    });
    const stage3 = createPipelineStage({
      index: 2,
      name: "K8S_CANARY_CLEAN",
      requiresList: [stage2.id],
      status: StageStatus.STAGE_NOT_STARTED_YET,
    });

    let current = makeRunningDeployment(
      "dep-running-1",
      [stage1, stage2, stage3],
      100
    );
    const { triggerDeploymentPoll } = setupPollingHandlers(() => current);

    renderPage("/deployments/dep-running-1");

    const logViewer = await screen.findByTestId("log-viewer");
    expect(
      within(logViewer).getByText("K8S_TRAFFIC_ROUTING")
    ).toBeInTheDocument();

    fireEvent.click(screen.getByText("K8S_CANARY_ROLLOUT"));
    await waitFor(() => {
      expect(
        within(screen.getByTestId("log-viewer")).getByText("K8S_CANARY_ROLLOUT")
      ).toBeInTheDocument();
    });

    // First poll: same default stage, updatedAt incremented.
    current = makeRunningDeployment(
      "dep-running-1",
      [stage1, stage2, stage3],
      104
    );
    await triggerDeploymentPoll("poll-at-104");
    expect(
      within(screen.getByTestId("log-viewer")).getByText("K8S_CANARY_ROLLOUT")
    ).toBeInTheDocument();

    // Second poll: default active stage advances to K8S_CANARY_CLEAN.
    current = makeRunningDeployment(
      "dep-running-1",
      [
        stage1,
        { ...stage2, status: StageStatus.STAGE_SUCCESS },
        { ...stage3, status: StageStatus.STAGE_RUNNING },
      ],
      108
    );
    await triggerDeploymentPoll("poll-at-108");
    expect(screen.getByText("K8S_CANARY_CLEAN")).toBeInTheDocument();
    expect(
      within(screen.getByTestId("log-viewer")).getByText("K8S_CANARY_ROLLOUT")
    ).toBeInTheDocument();
  });

  test("advances default active stage when user has not manually selected another stage", async () => {
    const stage1 = createPipelineStage({
      index: 0,
      name: "K8S_CANARY_ROLLOUT",
      requiresList: [],
      status: StageStatus.STAGE_RUNNING,
    });
    const stage2 = createPipelineStage({
      index: 1,
      name: "K8S_TRAFFIC_ROUTING",
      requiresList: [stage1.id],
      status: StageStatus.STAGE_NOT_STARTED_YET,
    });

    let current = makeRunningDeployment("dep-follow-1", [stage1, stage2], 100);
    const { triggerDeploymentPoll } = setupPollingHandlers(() => current);

    renderPage("/deployments/dep-follow-1");

    const logViewer = await screen.findByTestId("log-viewer");
    expect(
      within(logViewer).getByText("K8S_CANARY_ROLLOUT")
    ).toBeInTheDocument();

    current = makeRunningDeployment(
      "dep-follow-1",
      [
        { ...stage1, status: StageStatus.STAGE_SUCCESS },
        { ...stage2, status: StageStatus.STAGE_RUNNING },
      ],
      104
    );
    await triggerDeploymentPoll("poll-at-104");
    await waitFor(() => {
      expect(
        within(screen.getByTestId("log-viewer")).getByText(
          "K8S_TRAFFIC_ROUTING"
        )
      ).toBeInTheDocument();
    });
  });

  test("resumes following default progression after re-selecting the default active stage", async () => {
    const stage1 = createPipelineStage({
      index: 0,
      name: "K8S_CANARY_ROLLOUT",
      requiresList: [],
      status: StageStatus.STAGE_SUCCESS,
    });
    const stage2 = createPipelineStage({
      index: 1,
      name: "K8S_TRAFFIC_ROUTING",
      requiresList: [stage1.id],
      status: StageStatus.STAGE_RUNNING,
    });
    const stage3 = createPipelineStage({
      index: 2,
      name: "K8S_CANARY_CLEAN",
      requiresList: [stage2.id],
      status: StageStatus.STAGE_NOT_STARTED_YET,
    });

    let current = makeRunningDeployment(
      "dep-refollow-1",
      [stage1, stage2, stage3],
      100
    );
    const { triggerDeploymentPoll } = setupPollingHandlers(() => current);

    renderPage("/deployments/dep-refollow-1");

    const logViewer = await screen.findByTestId("log-viewer");
    expect(
      within(logViewer).getByText("K8S_TRAFFIC_ROUTING")
    ).toBeInTheDocument();

    // Select non-default stage, then click back onto the running default stage.
    fireEvent.click(screen.getByText("K8S_CANARY_ROLLOUT"));
    await waitFor(() => {
      expect(
        within(screen.getByTestId("log-viewer")).getByText("K8S_CANARY_ROLLOUT")
      ).toBeInTheDocument();
    });
    fireEvent.click(screen.getByText("K8S_TRAFFIC_ROUTING"));
    await waitFor(() => {
      expect(
        within(screen.getByTestId("log-viewer")).getByText(
          "K8S_TRAFFIC_ROUTING"
        )
      ).toBeInTheDocument();
    });

    current = makeRunningDeployment(
      "dep-refollow-1",
      [
        stage1,
        { ...stage2, status: StageStatus.STAGE_SUCCESS },
        { ...stage3, status: StageStatus.STAGE_RUNNING },
      ],
      104
    );
    await triggerDeploymentPoll("poll-at-104");
    await waitFor(() => {
      expect(
        within(screen.getByTestId("log-viewer")).getByText("K8S_CANARY_CLEAN")
      ).toBeInTheDocument();
    });
  });

  test("selects the first started stage when a deployment initially has none", async () => {
    const stage1 = createPipelineStage({
      index: 0,
      name: "K8S_CANARY_ROLLOUT",
      requiresList: [],
      status: StageStatus.STAGE_NOT_STARTED_YET,
    });
    let current = makeRunningDeployment("dep-pending-1", [stage1], 100);
    const { getPollCount, triggerDeploymentPoll } = setupPollingHandlers(
      () => current
    );

    renderPage("/deployments/dep-pending-1");

    await waitFor(() => {
      expect(getPollCount()).toBeGreaterThan(0);
    });
    expect(screen.queryByTestId("log-viewer")).not.toBeInTheDocument();

    current = makeRunningDeployment(
      "dep-pending-1",
      [{ ...stage1, status: StageStatus.STAGE_RUNNING }],
      104
    );
    await triggerDeploymentPoll("poll-at-104");
    await waitFor(() => {
      expect(
        within(screen.getByTestId("log-viewer")).getByText("K8S_CANARY_ROLLOUT")
      ).toBeInTheDocument();
    });
  });

  test("keeps log viewer closed across polling after user closes it", async () => {
    const stage1 = createPipelineStage({
      index: 0,
      name: "K8S_CANARY_ROLLOUT",
      requiresList: [],
      status: StageStatus.STAGE_RUNNING,
    });
    const stage2 = createPipelineStage({
      index: 1,
      name: "K8S_TRAFFIC_ROUTING",
      requiresList: [stage1.id],
      status: StageStatus.STAGE_NOT_STARTED_YET,
    });

    let current = makeRunningDeployment("dep-close-1", [stage1, stage2], 100);
    const { triggerDeploymentPoll } = setupPollingHandlers(() => current);

    renderPage("/deployments/dep-close-1");

    await screen.findByTestId("log-viewer");
    fireEvent.click(screen.getByRole("button", { name: "close log" }));
    await waitFor(() => {
      expect(screen.queryByTestId("log-viewer")).not.toBeInTheDocument();
    });

    current = makeRunningDeployment(
      "dep-close-1",
      [
        { ...stage1, status: StageStatus.STAGE_SUCCESS },
        { ...stage2, status: StageStatus.STAGE_RUNNING },
      ],
      104
    );
    await triggerDeploymentPoll("poll-at-104");
    expect(screen.queryByTestId("log-viewer")).not.toBeInTheDocument();
  });

  test("resets manual stage selection when switching to another deployment and back", async () => {
    const depAStage1 = createPipelineStage({
      index: 0,
      name: "K8S_CANARY_ROLLOUT",
      requiresList: [],
      status: StageStatus.STAGE_SUCCESS,
    });
    const depAStage2 = createPipelineStage({
      index: 1,
      name: "K8S_TRAFFIC_ROUTING",
      requiresList: [depAStage1.id],
      status: StageStatus.STAGE_RUNNING,
    });
    const depBStage1 = createPipelineStage({
      index: 0,
      name: "K8S_PRIMARY_ROLLOUT",
      requiresList: [],
      status: StageStatus.STAGE_RUNNING,
    });

    const depA = makeRunningDeployment("dep-a", [depAStage1, depAStage2], 100);
    const depB = makeRunningDeployment("dep-b", [depBStage1], 200);
    const deployments: Record<string, Deployment.AsObject> = {
      "dep-a": depA,
      "dep-b": depB,
    };

    server.use(
      createHandler<GetDeploymentResponse>("/GetDeployment", (requestData) => {
        const text = new TextDecoder().decode(requestData);
        const match = text.includes("dep-b") ? "dep-b" : "dep-a";
        const response = new GetDeploymentResponse();
        response.setDeployment(createDeploymentFromObject(deployments[match]));
        return response;
      }),
      createHandler<GetStageLogResponse>("/GetStageLog", () => {
        const response = new GetStageLogResponse();
        response.setBlocksList([]);
        response.setCompleted(false);
        return response;
      })
    );

    render(
      <MemoryRouter initialEntries={["/deployments/dep-a"]} initialIndex={0}>
        <nav>
          <Link to="/deployments/dep-a">go-a</Link>
          <Link to="/deployments/dep-b">go-b</Link>
        </nav>
        <Routes>
          <Route
            path="/deployments/:deploymentId"
            element={<DeploymentDetailPage />}
          />
        </Routes>
      </MemoryRouter>
    );

    const logViewerA = await screen.findByTestId("log-viewer");
    expect(
      within(logViewerA).getByText("K8S_TRAFFIC_ROUTING")
    ).toBeInTheDocument();

    fireEvent.click(screen.getByText("K8S_CANARY_ROLLOUT"));
    await waitFor(() => {
      expect(
        within(screen.getByTestId("log-viewer")).getByText("K8S_CANARY_ROLLOUT")
      ).toBeInTheDocument();
    });

    fireEvent.click(screen.getByText("go-b"));
    await waitFor(() => {
      expect(
        within(screen.getByTestId("log-viewer")).getByText(
          "K8S_PRIMARY_ROLLOUT"
        )
      ).toBeInTheDocument();
    });

    fireEvent.click(screen.getByText("go-a"));
    await waitFor(() => {
      expect(
        within(screen.getByTestId("log-viewer")).getByText(
          "K8S_TRAFFIC_ROUTING"
        )
      ).toBeInTheDocument();
    });
  });

  test("keeps a manually selected upcoming stage pinned even after it becomes and passes the default", async () => {
    const stage1 = createPipelineStage({
      index: 0,
      name: "K8S_CANARY_ROLLOUT",
      requiresList: [],
      status: StageStatus.STAGE_RUNNING,
    });
    const stage2 = createPipelineStage({
      index: 1,
      name: "K8S_TRAFFIC_ROUTING",
      requiresList: [stage1.id],
      status: StageStatus.STAGE_NOT_STARTED_YET,
    });
    const stage3 = createPipelineStage({
      index: 2,
      name: "K8S_CANARY_CLEAN",
      requiresList: [stage2.id],
      status: StageStatus.STAGE_NOT_STARTED_YET,
    });

    let current = makeRunningDeployment(
      "dep-upcoming-1",
      [stage1, stage2, stage3],
      100
    );
    const { triggerDeploymentPoll } = setupPollingHandlers(() => current);

    renderPage("/deployments/dep-upcoming-1");

    const logViewer = await screen.findByTestId("log-viewer");
    expect(
      within(logViewer).getByText("K8S_CANARY_ROLLOUT")
    ).toBeInTheDocument();

    // User manually selects stage2 while it has not started yet.
    fireEvent.click(screen.getByText("K8S_TRAFFIC_ROUTING"));
    await waitFor(() => {
      expect(
        within(screen.getByTestId("log-viewer")).getByText(
          "K8S_TRAFFIC_ROUTING"
        )
      ).toBeInTheDocument();
    });

    // stage2 becomes running, then completes and stage3 starts running.
    current = makeRunningDeployment(
      "dep-upcoming-1",
      [
        { ...stage1, status: StageStatus.STAGE_SUCCESS },
        { ...stage2, status: StageStatus.STAGE_RUNNING },
        stage3,
      ],
      104
    );
    await triggerDeploymentPoll("poll-at-104");

    current = makeRunningDeployment(
      "dep-upcoming-1",
      [
        { ...stage1, status: StageStatus.STAGE_SUCCESS },
        { ...stage2, status: StageStatus.STAGE_SUCCESS },
        { ...stage3, status: StageStatus.STAGE_RUNNING },
      ],
      108
    );
    await triggerDeploymentPoll("poll-at-108");

    expect(
      within(screen.getByTestId("log-viewer")).getByText("K8S_TRAFFIC_ROUTING")
    ).toBeInTheDocument();
  });

  test("fetches logs when a pinned upcoming stage first appears finished on the final poll", async () => {
    const stage1 = createPipelineStage({
      index: 0,
      name: "K8S_CANARY_ROLLOUT",
      requiresList: [],
      status: StageStatus.STAGE_RUNNING,
    });
    const stage2 = createPipelineStage({
      index: 1,
      name: "K8S_CANARY_CLEAN",
      requiresList: [stage1.id],
      status: StageStatus.STAGE_NOT_STARTED_YET,
    });

    let current = makeRunningDeployment(
      "dep-final-log-1",
      [stage1, stage2],
      100
    );
    const { triggerDeploymentPoll } = setupPollingHandlers(() => current);

    renderPage("/deployments/dep-final-log-1");

    await screen.findByTestId("log-viewer");
    fireEvent.click(screen.getByText("K8S_CANARY_CLEAN"));
    await waitFor(() => {
      expect(
        within(screen.getByTestId("log-viewer")).getByText("K8S_CANARY_CLEAN")
      ).toBeInTheDocument();
    });

    current = makeRunningDeployment(
      "dep-final-log-1",
      [
        { ...stage1, status: StageStatus.STAGE_SUCCESS },
        { ...stage2, status: StageStatus.STAGE_SUCCESS },
      ],
      104,
      DeploymentStatus.DEPLOYMENT_SUCCESS
    );
    await triggerDeploymentPoll("poll-at-104");
    await waitFor(() => {
      expect(
        within(screen.getByTestId("log-viewer")).getByText(
          new RegExp(`log-for:.*${stage2.id}`)
        )
      ).toBeInTheDocument();
    });
  });

  test("resumes following default progression and opens approval dialog when clicking default approval stage", async () => {
    const stage1 = createPipelineStage({
      index: 0,
      name: "K8S_CANARY_ROLLOUT",
      requiresList: [],
      status: StageStatus.STAGE_SUCCESS,
    });
    const stage2 = createPipelineStage({
      index: 1,
      name: "WAIT_APPROVAL",
      requiresList: [stage1.id],
      status: StageStatus.STAGE_RUNNING,
    });
    const stage3 = createPipelineStage({
      index: 2,
      name: "K8S_CANARY_CLEAN",
      requiresList: [stage2.id],
      status: StageStatus.STAGE_NOT_STARTED_YET,
    });

    let current = makeRunningDeployment(
      "dep-approval-1",
      [stage1, stage2, stage3],
      100
    );
    const { triggerDeploymentPoll } = setupPollingHandlers(() => current);

    renderPage("/deployments/dep-approval-1");

    const logViewer = await screen.findByTestId("log-viewer");
    expect(within(logViewer).getByText("WAIT_APPROVAL")).toBeInTheDocument();

    // Pin to an earlier stage.
    fireEvent.click(screen.getByText("K8S_CANARY_ROLLOUT"));
    await waitFor(() => {
      expect(
        within(screen.getByTestId("log-viewer")).getByText("K8S_CANARY_ROLLOUT")
      ).toBeInTheDocument();
    });

    // Click the running default approval stage: dialog opens and viewer resumes following.
    fireEvent.click(screen.getByText("WAIT_APPROVAL"));
    expect(await screen.findByText("Approve stage")).toBeInTheDocument();
    await waitFor(() => {
      expect(
        within(screen.getByTestId("log-viewer")).getByText("WAIT_APPROVAL")
      ).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole("button", { name: "CANCEL" }));
    current = makeRunningDeployment(
      "dep-approval-1",
      [
        stage1,
        { ...stage2, status: StageStatus.STAGE_SUCCESS },
        { ...stage3, status: StageStatus.STAGE_RUNNING },
      ],
      104
    );
    await triggerDeploymentPoll("poll-at-104");
    await waitFor(() => {
      expect(
        within(screen.getByTestId("log-viewer")).getByText("K8S_CANARY_CLEAN")
      ).toBeInTheDocument();
    });
  });
});
