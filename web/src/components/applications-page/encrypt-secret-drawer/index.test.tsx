import { waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { setupServer } from "msw/node";
import { dummyPiped } from "~/__fixtures__/dummy-piped";
import {
  generateApplicationSealedSecretHandler,
  pipedHandlers,
} from "~/mocks/services/piped";
import { render, screen } from "~~/test-utils/index";
import { EncryptSecretDrawer } from ".";

const server = setupServer();

beforeAll(() => {
  server.listen();
});

afterEach(() => {
  server.resetHandlers();
});

afterAll(() => {
  server.close();
});

test("clears sealed secret when closed", async () => {
  server.use(...pipedHandlers, generateApplicationSealedSecretHandler);
  const handleClose = jest.fn();
  render(<EncryptSecretDrawer open onClose={handleClose} />);

  await userEvent.click(screen.getByRole("combobox", { name: /Piped/i }));
  await userEvent.click(
    await screen.findByRole("option", {
      name: `${dummyPiped.name} (${dummyPiped.id})`,
    })
  );
  await userEvent.type(
    screen.getByRole("textbox", { name: "Secret Data" }),
    "secret"
  );
  await userEvent.click(screen.getByRole("button", { name: "Encrypt" }));

  await waitFor(() =>
    expect(screen.getByText("Encrypted secret data")).toBeInTheDocument()
  );

  await userEvent.click(screen.getByRole("button", { name: "Close" }));

  await waitFor(() => expect(handleClose).toHaveBeenCalled());
  await waitFor(() =>
    expect(screen.queryByText("Encrypted secret data")).not.toBeInTheDocument()
  );
});

test("clears sealed secret when reopened", async () => {
  server.use(...pipedHandlers, generateApplicationSealedSecretHandler);
  const { rerender } = render(<EncryptSecretDrawer open onClose={jest.fn()} />);

  await userEvent.click(screen.getByRole("combobox", { name: /Piped/i }));
  await userEvent.click(
    await screen.findByRole("option", {
      name: `${dummyPiped.name} (${dummyPiped.id})`,
    })
  );
  await userEvent.type(
    screen.getByRole("textbox", { name: "Secret Data" }),
    "secret"
  );
  await userEvent.click(screen.getByRole("button", { name: "Encrypt" }));

  await waitFor(() =>
    expect(screen.getByText("Encrypted secret data")).toBeInTheDocument()
  );

  rerender(<EncryptSecretDrawer open={false} onClose={jest.fn()} />);
  rerender(<EncryptSecretDrawer open onClose={jest.fn()} />);

  await waitFor(() =>
    expect(screen.queryByText("Encrypted secret data")).not.toBeInTheDocument()
  );
  expect(screen.getByRole("textbox", { name: "Secret Data" })).toHaveValue("");
});
