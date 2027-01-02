import userEvent from "@testing-library/user-event";
import { ListPipedsResponse } from "pipecd/web/api_client/service_pb";
import { createPipedFromObject, dummyPiped } from "~/__fixtures__/dummy-piped";
import { createHandler } from "~/mocks/create-handler";
import { server } from "~/mocks/server";
import { render, screen } from "~~/test-utils";
import { PipedSelect } from "./piped-select";

beforeAll(() => {
  server.listen();
});

afterEach(() => {
  server.resetHandlers();
});

afterAll(() => {
  server.close();
});

test("Keep the order of pipeds with the same name", async () => {
  server.use(
    createHandler<ListPipedsResponse>("/ListPipeds", () => {
      const response = new ListPipedsResponse();
      response.setPipedsList([
        createPipedFromObject({ ...dummyPiped, id: "piped-1", name: "api" }),
        createPipedFromObject({ ...dummyPiped, id: "piped-2", name: "api" }),
      ]);
      return response;
    })
  );

  render(<PipedSelect value="" onChange={() => null} />);

  await userEvent.click(screen.getByRole("combobox"));
  const options = await screen.findAllByRole("option");

  expect(options.map((option) => option.textContent)).toEqual([
    "api (piped-1)",
    "api (piped-2)",
  ]);
});
