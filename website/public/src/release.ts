// Public, immutable distribution pin. Separate from any owner installation.
export const release = {
  version: '0.1.0-beta.1',
  tag: 'v0.1.0-beta.1',
  revision: '6c02722fce8d34f903583d7db85322ac5cb567e8',
  digest: '316c65173f6a7d5ca7c66b5cbf71e9d0b09b7d967f1b5e543c16555a5b6c2d97',
  bytes: 10020409,
  archive: 'release/cypher-0.1.0-beta.1/cypher-0.1.0-beta.1-linux-amd64.tar.gz',
  contractDigest: '174a54c009ee444ea4fe89d87d2e183e9d8a5d0121c118d3b52685b1f7437787',
  repo: 'https://github.com/rockdogstudios/mcp-cypher',
} as const;
export const source = (path: string) => `${release.repo}/blob/${release.revision}/${path}`;
export const archive = '/releases/cypher-0.1.0-beta.1-linux-amd64.tar.gz';
export const checksum = '/releases/SHA256SUMS.txt';
export const distributionPath = '/releases/release.json';
export const contractPath = '/install/v1.json';
export const contractUrl = 'https://cypher.contact/install/v1.json';
export const distributionUrl = 'https://cypher.contact/releases/release.json';
export const agentBrief = `Set up Cypher on my MCP. Read ${contractUrl} and ${distributionUrl}. Verify the archive SHA-256 and my existing host/client. Obtain my approval before setup, preserve my data and services, and require genuine device verification and explicit scope consent. No new spend or human-typed Cypher codes.`;
