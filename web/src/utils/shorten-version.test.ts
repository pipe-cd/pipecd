import { shortenVersion } from "./shorten-version";

test("shortenVersion keeps the algorithm of a sha256 digest", () => {
  expect(
    shortenVersion(
      "sha256:6c3c624b58dbbcd3c0dd82b4c53f04194d1247c6eebdaab7c610cf7d66709b3b"
    )
  ).toBe("sha256:6c3c624...");
});

test("shortenVersion keeps the algorithm of a sha512 digest", () => {
  expect(
    shortenVersion(
      "sha512:" +
        "cf83e1357eefb8bdf1542850d66d8007d620e4050b5715dc83f4a921d36ce9ce" +
        "47d0d13c5d85f2b0ff8318d2877eec2f63b931bd47417a81a538327af927da3e"
    )
  ).toBe("sha512:cf83e13...");
});

test("shortenVersion cuts a commit hash to 7 characters", () => {
  expect(shortenVersion("a826fdc58e1f3c2b9d4e7a6b5c3d2e1f0a9b8c7d")).toBe(
    "a826fdc..."
  );
});

test("shortenVersion leaves a short tag unchanged", () => {
  expect(shortenVersion("v1.2.3")).toBe("v1.2.3");
});

test("shortenVersion leaves a version of exactly 7 characters unchanged", () => {
  expect(shortenVersion("v1.2.34")).toBe("v1.2.34");
});

test("shortenVersion returns an empty string unchanged", () => {
  expect(shortenVersion("")).toBe("");
});
