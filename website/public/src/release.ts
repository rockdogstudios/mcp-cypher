// Public, immutable distribution pin. Separate from any owner installation.
export const release = {
  version: '0.1.0-rc.4.native.6',
  revision: '058f948ae9947c18b61d1b2603fcd3064bf07764',
  digest: '2ca715c9c60721702c5ba40962e826d58b446d6bab04e0c64fa51736bcc56a05',
  bytes: 10022322,
  archive: 'release/cypher-0.1.0-rc.4.native.6/cypher-0.1.0-rc.4.native.6-linux-amd64.tar.gz',
  contractDigest: 'ca2bb3404947845c5da666b3e75e3de9a8c6f8e48d9c424cf75ecb39b86f2d63',
  repo: 'https://github.com/rockdogstudios/mcp-cypher',
} as const;
export const source = (path: string) => `${release.repo}/blob/${release.revision}/${path}`;
export const archive = '/releases/cypher-0.1.0-rc.4.native.6-linux-amd64.tar.gz';
export const checksum = '/releases/SHA256SUMS.txt';
export const distributionPath = '/releases/release.json';
export const contractPath = '/install/v1.json';
export const contractUrl = 'https://cypher.contact/install/v1.json';
export const distributionUrl = 'https://cypher.contact/releases/release.json';
export const agentBrief = `Set up Cypher on my MCP. Read ${contractUrl} and ${distributionUrl}. Verify the archive SHA-256 and my existing host/client. Obtain my approval before setup, preserve my data and services, and require genuine device verification and explicit scope consent. No new spend or human-typed Cypher codes.`;
