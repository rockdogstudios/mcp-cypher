// Public, immutable distribution pin. Separate from any owner installation.
export const release = {
  version: '0.1.0-beta.5',
  tag: 'v0.1.0-beta.5',
  revision: 'd20a00d205311c73a96863175636cce07bcb9982',
  digest: '985f1878663745a8c287b654e2963e14bf2a4f56de75499019aefedd048388f8',
  bytes: 10190060,
  archive: 'release/cypher-0.1.0-beta.5/cypher-0.1.0-beta.5-linux-amd64.tar.gz',
  contractDigest: '69b7efcaf854ae4cc7c207a51dac3ab034b5c0d190d867c4e8fa54a1c7c7e568',
  repo: 'https://github.com/rockdogstudios/mcp-cypher',
} as const;
export const source = (path: string) => `${release.repo}/blob/${release.revision}/${path}`;
export const archive = '/releases/cypher-0.1.0-beta.5-linux-amd64.tar.gz';
export const checksum = '/releases/SHA256SUMS.txt';
export const distributionPath = '/releases/release.json';
export const contractPath = '/install/v1.json';
export const contractUrl = 'https://cypher.contact/install/v1.json';
export const distributionUrl = 'https://cypher.contact/releases/release.json';
export const agentBrief = `Set up Cypher on my MCP. Read ${contractUrl} and ${distributionUrl}. Verify the archive SHA-256 and my existing host/client. Obtain my approval before setup, preserve my data and services, and require genuine device verification and explicit scope consent. No new spend or human-typed Cypher codes.`;
