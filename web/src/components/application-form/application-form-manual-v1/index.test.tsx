import userEvent from "@testing-library/user-event";
import {
  ListPipedsResponse,
  UpdateApplicationRequest,
  UpdateApplicationResponse,
} from "pipecd/web/api_client/service_pb";
import { UI_TEXT_CANCEL, UI_TEXT_SAVE } from "~/constants/ui-text";
import ApplicationFormManualV1 from ".";
import { render, screen, waitFor } from "~~/test-utils";
import { server } from "~/mocks/server";
import { createHandler } from "~/mocks/create-handler";
import { createPipedFromObject, dummyPiped } from "~/__fixtures__/dummy-piped";
import { dummyRepo } from "~/__fixtures__/dummy-repo";
import { dummyApplicationPipedV1 } from "~/__fixtures__/dummy-application";

const onClose = jest.fn();
const onFinished = jest.fn();
const TITLE = "title";

beforeAll(() => {
  server.listen();
});

afterEach(() => {
  server.resetHandlers();
});

afterAll(() => {
  server.close();
});

describe("ApplicationFormManualV1", () => {
  it("renders without crashing", () => {
    render(
      <ApplicationFormManualV1
        onClose={onClose}
        onFinished={onFinished}
        title="title"
      />,
      {}
    );
  });

  describe("Test ui create application", () => {
    beforeEach(() => {
      render(
        <ApplicationFormManualV1
          onClose={onClose}
          onFinished={onFinished}
          title={TITLE}
        />
      );
    });

    it("should have correct title", () => {
      expect(screen.getByText(TITLE)).toBeInTheDocument();
    });

    it("calls onClose when cancel button is clicked", () => {
      const button = screen.getByRole("button", { name: UI_TEXT_CANCEL });
      button.click();
      expect(onClose).toHaveBeenCalledTimes(1);
    });

    it("button save is disabled initially", () => {
      const button = screen.getByRole("button", { name: UI_TEXT_SAVE });
      expect(button).toBeDisabled();
    });

    it('form contain input label "Name"', () => {
      const input = screen.getByLabelText(/^Name/i);
      expect(input).toBeInTheDocument();
      expect(input).not.toBeDisabled();
    });

    it('form contain input label "Piped"', async () => {
      const input = screen.getByRole("combobox", { name: "Piped" });
      expect(input).toBeInTheDocument();
      await waitFor(() => {
        expect(input).not.toHaveAttribute("aria-disabled", "true");
      });
    });

    it('form contain input label "Repository"', () => {
      const input = screen.getByRole("combobox", { name: "Repository" });
      expect(input).toBeInTheDocument();
      expect(input).toHaveAttribute("aria-disabled", "true");
    });

    it('form contain input label "Path"', () => {
      const input = screen.getByLabelText(/^Path/i);
      expect(input).toBeInTheDocument();
      expect(input).toBeDisabled();
    });

    it('form contain input label "Config Filename"', () => {
      const input = screen.getByLabelText(/^Config Filename/i);
      expect(input).toBeInTheDocument();
      expect(input).toHaveValue("app.pipecd.yaml");
      expect(input).toBeDisabled();
    });
  });

  describe("Test ui edit application", () => {
    beforeEach(() => {
      render(
        <ApplicationFormManualV1
          onClose={onClose}
          onFinished={onFinished}
          title={TITLE}
          detailApp={dummyApplicationPipedV1}
        />
      );
    });

    it("should have correct title", () => {
      expect(screen.getByText(TITLE)).toBeInTheDocument();
    });

    it("calls onClose when cancel button is clicked", () => {
      const button = screen.getByRole("button", { name: UI_TEXT_CANCEL });
      button.click();
      expect(onClose).toHaveBeenCalledTimes(1);
    });

    it("button save is disabled initially", () => {
      const button = screen.getByRole("button", { name: UI_TEXT_SAVE });
      expect(button).toBeDisabled();
    });

    it('form contain input label "Name" and disabled initially', () => {
      const input = screen.getByLabelText(/^Name/i);
      expect(input).toBeInTheDocument();
      expect(input).toBeDisabled();
    });

    it('form contain input label "Piped"', async () => {
      const input = screen.getByRole("combobox", { name: "Piped" });
      expect(input).toBeInTheDocument();
      await waitFor(() => {
        expect(input).not.toHaveAttribute("aria-disabled", "true");
      });
    });

    it('form contain input label "Repository" and disabled initially', () => {
      const input = screen.getByLabelText(/^Repository/i);
      expect(input).toBeInTheDocument();
      expect(input).toHaveAttribute("aria-disabled", "true");
    });

    it('form contain input label "Path" and disabled initially', () => {
      const input = screen.getByLabelText(/^Path/i);
      expect(input).toBeInTheDocument();
      expect(input).toBeDisabled();
    });

    it('form contain input label "Config Filename"', () => {
      const input = screen.getByLabelText(/^Config Filename/i);
      expect(input).toBeInTheDocument();
    });
  });

  it("preserves repository fields and allows saving after changing piped in edit mode", async () => {
    const secondPiped = {
      ...dummyPiped,
      id: "second-piped",
      name: "second-piped",
      pluginsList: [{ name: "kubernetes", deployTargetsList: ["prod"] }],
      repositoriesList: [dummyRepo],
    };
    let capturedRequest: UpdateApplicationRequest.AsObject | undefined;
    server.use(
      createHandler<ListPipedsResponse>("/ListPipeds", () => {
        const response = new ListPipedsResponse();
        response.setPipedsList([
          createPipedFromObject(dummyPiped),
          createPipedFromObject(secondPiped),
        ]);
        return response;
      }),
      createHandler<UpdateApplicationResponse>("/UpdateApplication", (body) => {
        capturedRequest = UpdateApplicationRequest.deserializeBinary(
          body
        ).toObject();
        return new UpdateApplicationResponse();
      })
    );

    const detailApp = {
      ...dummyApplicationPipedV1,
      deployTargetsByPluginMap: [
        ["kubernetes", { deployTargetsList: ["local"] }],
      ] as Array<[string, { deployTargetsList: string[] }]>,
      gitPath: {
        configFilename: "custom.pipecd.yaml",
        path: "dir/dir1",
        url: "",
        repo: dummyRepo,
      },
    };
    const handleFinished = jest.fn();

    render(
      <ApplicationFormManualV1
        onClose={onClose}
        onFinished={handleFinished}
        title={TITLE}
        detailApp={detailApp}
      />
    );

    const pipedSelect = screen.getByRole("combobox", { name: "Piped" });
    await waitFor(() => {
      expect(pipedSelect).not.toHaveAttribute("aria-disabled", "true");
    });
    expect(screen.getByText("local - kubernetes")).toBeInTheDocument();

    await userEvent.click(pipedSelect);
    await userEvent.click(
      screen.getByRole("option", { name: "second-piped (second-piped)" })
    );

    expect(
      screen.getByRole("combobox", { name: "Repository" })
    ).toHaveTextContent(dummyRepo.id);
    expect(screen.getByLabelText(/^Path/i)).toHaveValue("dir/dir1");
    expect(screen.getByLabelText(/^Config Filename/i)).toHaveValue(
      "custom.pipecd.yaml"
    );
    expect(screen.queryByText("local - kubernetes")).not.toBeInTheDocument();

    const saveButton = screen.getByRole("button", { name: UI_TEXT_SAVE });
    await waitFor(() => {
      expect(saveButton).toBeEnabled();
    });

    await userEvent.click(
      screen.getByRole("combobox", { name: "Deploy targets" })
    );
    await userEvent.click(
      screen.getByRole("option", { name: "prod - kubernetes" })
    );

    await userEvent.click(saveButton);

    await waitFor(() => {
      expect(capturedRequest).toMatchObject({
        applicationId: detailApp.id,
        pipedId: secondPiped.id,
        configFilename: "custom.pipecd.yaml",
        deployTargetsByPluginMap: [
          ["kubernetes", { deployTargetsList: ["prod"] }],
        ],
      });
    });
    await waitFor(() => {
      expect(handleFinished).toHaveBeenCalledTimes(1);
    });
  });

  it("clears repository fields when changing piped in create mode", async () => {
    const secondPiped = {
      ...dummyPiped,
      id: "second-piped",
      name: "second-piped",
      repositoriesList: [dummyRepo],
    };
    server.use(
      createHandler<ListPipedsResponse>("/ListPipeds", () => {
        const response = new ListPipedsResponse();
        response.setPipedsList([
          createPipedFromObject(dummyPiped),
          createPipedFromObject(secondPiped),
        ]);
        return response;
      })
    );

    render(
      <ApplicationFormManualV1
        onClose={onClose}
        onFinished={onFinished}
        title={TITLE}
      />
    );

    const pipedSelect = screen.getByRole("combobox", { name: "Piped" });
    await waitFor(() => {
      expect(pipedSelect).not.toHaveAttribute("aria-disabled", "true");
    });

    await userEvent.click(pipedSelect);
    await userEvent.click(
      screen.getByRole("option", {
        name: `${dummyPiped.name} (${dummyPiped.id})`,
      })
    );

    await userEvent.type(screen.getByLabelText(/^Name/i), "new-app");
    await userEvent.click(screen.getByRole("combobox", { name: "Repository" }));
    await userEvent.click(screen.getByRole("option", { name: dummyRepo.id }));
    await userEvent.type(screen.getByLabelText(/^Path/i), "app/dir");

    await userEvent.click(pipedSelect);
    await userEvent.click(
      screen.getByRole("option", { name: "second-piped (second-piped)" })
    );

    expect(screen.getByLabelText(/^Name/i)).toHaveValue("new-app");
    expect(screen.getByLabelText(/^Path/i)).toHaveValue("");
    expect(screen.getByLabelText(/^Config Filename/i)).toHaveValue(
      "app.pipecd.yaml"
    );
  });
});
