// Public, immutable distribution pin. Separate from any owner installation.
export const release = {
  version: '0.1.0-beta.2',
  tag: 'v0.1.0-beta.2',
  revision: 'a3f27d6f2d3cb41292cd3d2da67edf682cfdf486',
  digest: 'd39ef7600fab87f48bdb6f269c4aa1b4f4c65ae0da48dace047a054ccbc32938',
  bytes: 10006290,
  archive: 'release/cypher-0.1.0-beta.2/cypher-0.1.0-beta.2-linux-amd64.tar.gz',
  contractDigest: '4dc74a085ffc67fa64ce80bdeecfb54e9836e03bd4716bce56f3546d6579e1a5',
  repo: 'https://github.com/rockdogstudios/mcp-cypher',
} as const;
export const source = (path: string) => `${release.repo}/blob/${release.revision}/${path}`;
export const archive = '/releases/cypher-0.1.0-beta.2-linux-amd64.tar.gz';
export const offlineAdmin = {
  name: 'cypher-0.1.0-beta.2-offline-admin.tar.gz',
  digest: '5934b742ca138a19efc7c70c2fdce548be7c8b3d00197597388b4e19d451e6ef',
  bytes: 21286,
} as const;
export const offlineArchive = `/releases/${offlineAdmin.name}`;
export const checksum = '/releases/SHA256SUMS.txt';
export const distributionPath = '/releases/release.json';
export const contractPath = '/install/v1.json';
export const contractUrl = 'https://cypher.contact/install/v1.json';
export const distributionUrl = 'https://cypher.contact/releases/release.json';
export const agentBrief = `Set up Cypher on my MCP. Read ${contractUrl} and ${distributionUrl}. Verify the archive SHA-256 and my existing host/client. Obtain my approval before setup, preserve my data and services, and require genuine device verification and explicit scope consent. No new spend or human-typed Cypher codes.`;
