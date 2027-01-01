import { fireEvent, screen, waitFor } from "@testing-library/react";
import {
  GetProjectResponse,
  UpdateProjectSSOConfigRequest,
  UpdateProjectSSOConfigResponse,
} from "pipecd/web/api_client/service_pb";
import { ProjectSSOConfig } from "pipecd/web/model/project_pb";
import { render } from "~~/test-utils";
import {
  createProjectFromObject,
  dummyProject,
} from "~/__fixtures__/dummy-project";
import { createHandler } from "~/mocks/create-handler";
import { server } from "~/mocks/server";
import { UI_TEXT_CANCEL, UI_TEXT_SAVE } from "~/constants/ui-text";
import { GithubSSOForm } from "./index";

beforeAll(() => server.listen());
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function mockProjectWithGithubSSO(baseUrl: string, uploadUrl: string): void {
  server.use(
    createHandler<GetProjectResponse>("/GetProject", () => {
      const response = new GetProjectResponse();
      const project = createProjectFromObject({
        ...dummyProject,
        sharedSsoName: "",
      });
      const sso = new ProjectSSOConfig();
      const github = new ProjectSSOConfig.GitHub();
      github.setClientId("existing-id");
      github.setClientSecret("existing-secret");
      github.setBaseUrl(baseUrl);
      github.setUploadUrl(uploadUrl);
      sso.setGithub(github);
      project.setSso(sso);
      response.setProject(project);
      return response;
    })
  );
}

describe("GithubSSOForm", () => {
  it("renders without crashing", () => {
    render(<GithubSSOForm />);
    // Check for a heading, label, or unique element in the form
    // Adjust the text below to match your component's actual content
    expect(
      screen.getByRole("heading", { name: /Single Sign-On/i })
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "Single sign-on (SSO) allows users to log in to PipeCD by relying on a trusted third party service. Currently, only GitHub is supported."
      )
    ).toBeInTheDocument();
  });

  it("clears entered clientId and clientSecret when dialog is reopened after cancel or save", async () => {
    mockProjectWithGithubSSO(
      "https://github.example.com",
      "https://uploads.example.com"
    );
    const savedRequests: UpdateProjectSSOConfigRequest.AsObject[] = [];
    server.use(
      createHandler<UpdateProjectSSOConfigResponse>(
        "/UpdateProjectSSOConfig",
        (reqData) => {
          savedRequests.push(
            UpdateProjectSSOConfigRequest.deserializeBinary(reqData).toObject()
          );
          return new UpdateProjectSSOConfigResponse();
        }
      )
    );

    render(<GithubSSOForm />);

    const editButton = await screen.findByRole("button");
    fireEvent.click(editButton);

    const clientIdInput = await screen.findByLabelText(/Client ID/i);
    const clientSecretInput = screen.getByLabelText(/Client Secret/i);
    fireEvent.change(clientIdInput, { target: { value: "temp-id" } });
    fireEvent.change(clientSecretInput, { target: { value: "temp-secret" } });

    fireEvent.click(screen.getByRole("button", { name: UI_TEXT_CANCEL }));
    await waitFor(() => {
      expect(
        screen.queryByRole("dialog", { name: /Edit Single Sign-On/i })
      ).not.toBeInTheDocument();
    });
    expect(savedRequests).toHaveLength(0);

    fireEvent.click(editButton);
    expect(await screen.findByLabelText(/Client ID/i)).toHaveValue("");
    expect(screen.getByLabelText(/Client Secret/i)).toHaveValue("");

    fireEvent.change(screen.getByLabelText(/Client ID/i), {
      target: { value: "saved-id" },
    });
    fireEvent.change(screen.getByLabelText(/Client Secret/i), {
      target: { value: "saved-secret" },
    });
    fireEvent.click(screen.getByRole("button", { name: UI_TEXT_SAVE }));

    await waitFor(() => {
      expect(
        screen.queryByRole("dialog", { name: /Edit Single Sign-On/i })
      ).not.toBeInTheDocument();
    });
    await waitFor(() => expect(savedRequests).toHaveLength(1));
    expect(savedRequests[0].sso?.github).toEqual({
      clientId: "saved-id",
      clientSecret: "saved-secret",
      baseUrl: "https://github.example.com",
      uploadUrl: "https://uploads.example.com",
      proxyUrl: "",
    });

    fireEvent.click(editButton);
    expect(await screen.findByLabelText(/Client ID/i)).toHaveValue("");
    expect(screen.getByLabelText(/Client Secret/i)).toHaveValue("");
    expect(screen.getByLabelText(/Base URL/i)).toHaveValue(
      "https://github.example.com"
    );
    expect(screen.getByLabelText(/Upload URL/i)).toHaveValue(
      "https://uploads.example.com"
    );
  });
});
