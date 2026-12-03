// Public, immutable distribution pin. Separate from any owner installation.
export const release = {
  version: '0.1.0-beta.3',
  tag: 'v0.1.0-beta.3',
  revision: '1fec6aedb5a53d9d75bf359eb41afc929eb63df3',
  digest: 'ce11c5e2f62d03667ceeef132d6448a12b485307ef3f8fc05d90d3ad091e02f1',
  bytes: 10174105,
  archive: 'release/cypher-0.1.0-beta.3/cypher-0.1.0-beta.3-linux-amd64.tar.gz',
  contractDigest: '7fbab8ff577e46bd7625fc712831d60b00ebfd48dd62996df4283df00aa15b1c',
  repo: 'https://github.com/rockdogstudios/mcp-cypher',
} as const;
export const source = (path: string) => `${release.repo}/blob/${release.revision}/${path}`;
export const archive = '/releases/cypher-0.1.0-beta.3-linux-amd64.tar.gz';
export const checksum = '/releases/SHA256SUMS.txt';
export const distributionPath = '/releases/release.json';
export const contractPath = '/install/v1.json';
export const contractUrl = 'https://cypher.contact/install/v1.json';
export const distributionUrl = 'https://cypher.contact/releases/release.json';
export const agentBrief = `Set up Cypher on my MCP. Read ${contractUrl} and ${distributionUrl}. Verify the archive SHA-256 and my existing host/client. Obtain my approval before setup, preserve my data and services, and require genuine device verification and explicit scope consent. No new spend or human-typed Cypher codes.`;
