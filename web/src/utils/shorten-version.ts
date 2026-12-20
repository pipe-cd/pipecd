// Matches an OCI content digest such as "sha256:<hex>".
// https://github.com/opencontainers/image-spec/blob/main/descriptor.md#digests
const DIGEST_PATTERN = /^([a-z0-9]+(?:[+._-][a-z0-9]+)*):([a-f0-9]{32,})$/;

const SHORT_LENGTH = 7;

/**
 * Shorten a version for display.
 * Digests keep their algorithm and the first 7 hex characters,
 * other versions longer than 7 characters are cut like a commit hash.
 */
export const shortenVersion = (version: string): string => {
  const digest = version.match(DIGEST_PATTERN);
  if (digest) {
    const [, algorithm, hex] = digest;
    return `${algorithm}:${hex.slice(0, SHORT_LENGTH)}...`;
  }

  if (version.length > SHORT_LENGTH) {
    return `${version.slice(0, SHORT_LENGTH)}...`;
  }

  return version;
};
