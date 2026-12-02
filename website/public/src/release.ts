// Immutable product release references, not a personal endpoint or media service.
export const release = {
  version: '0.1.0-rc.2',
  revision: '9fc9f2d01cb2fa2c7fd46b1448a2e1a050de08df',
  digest: 'c75a3ab75218669cd2217b67909c1a0be47427e6d8a1da6cd2f9db50d39fb168',
  archive: 'release/cypher-0.1.0-rc.2/cypher-0.1.0-rc.2-linux-amd64.tar.gz',
  repo: 'https://github.com/rockdogstudios/mcp-cypher',
} as const;
export const source = (path: string) => `${release.repo}/blob/${release.revision}/${path}`;
export const archive = `${release.repo}/raw/${release.revision}/${release.archive}`;
export const contractPath = '/install/v1.json';
export const contractUrl = `${release.repo}/raw/${release.revision}/transport/install-v1.json`;
export const agentBrief = `Read ${contractUrl}. Check my system requirements, verify the archive SHA-256, and present an installation plan for my approval. Do not install or provision anything until I approve.`;
