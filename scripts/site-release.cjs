'use strict';

const { execFileSync } = require('node:child_process');
const { createHash } = require('node:crypto');
const { readFileSync } = require('node:fs');

const repository = 'paulkakell/sovereign-conquest';
const image = 'ghcr.io/' + repository + '-site';
const docker = (...args) => execFileSync('docker', args, { encoding: 'utf8', timeout: 180000 });
const versionPattern = /^\d{2}\.\d{2}\.\d{2}$/;

function digest(value) {
  if (typeof value !== 'string' || !/^sha256:[a-f0-9]{64}$/.test(value)) {
    throw new Error('Invalid site digest');
  }
  return value;
}

function metadata({ context, env = process.env, read = path => readFileSync(path, 'utf8') }) {
  const { repo, sha, ref, eventName } = context;
  if (repo.owner + '/' + repo.repo !== repository || ref !== 'refs/heads/main' ||
      !['push', 'workflow_dispatch'].includes(eventName) || !/^[a-f0-9]{40}$/.test(sha) ||
      env.IMAGE !== image || !/^\d+$/.test(env.GITHUB_RUN_ID) || !/^\d+$/.test(env.GITHUB_RUN_ATTEMPT)) {
    throw new Error('Only the trusted site workflow on main may publish');
  }
  const version = read('public-site/VERSION').trim();
  if (!versionPattern.test(version) || version !== env.SITE_VERSION) throw new Error('Site version mismatch');
  const body = read('docs/RELEASE_NOTES_site_' + version + '.md').trim();
  if (!body) throw new Error('Site release notes are empty');
  const short = 'sha-' + sha.slice(0, 12);
  const candidate = image + ':' + [short, env.GITHUB_RUN_ID, env.GITHUB_RUN_ATTEMPT].join('-');
  return { version, body, short, candidate, tag: 'site-v' + version, config: digest(env.SITE_CONFIG) };
}

async function assertMain({ github, context }) {
  const main = await github.rest.repos.getBranch({ ...context.repo, branch: 'main' });
  if (main.data.commit.sha !== context.sha) throw new Error('Main moved during site release');
}

function resolveManifest(run, ref, optional = false) {
  let output;
  try {
    output = run('buildx', 'imagetools', 'inspect', ref, '--format', '{{json .Manifest}}');
  } catch (e) {
    // Treat only an explicit registry miss as absence. Denied, unreachable and
    // malformed responses must never authorize replacing a published tag.
    if (optional && String(e.stderr).trim() === 'ERROR: ' + ref + ': not found') return null;
    throw e;
  }
  return digest(JSON.parse(output).digest);
}

function verifyManifest(run, expected, config) {
  const raw = run('buildx', 'imagetools', 'inspect', image + '@' + digest(expected), '--raw');
  const actual = 'sha256:' + createHash('sha256').update(raw).digest('hex');
  const manifest = JSON.parse(raw);
  if (actual !== expected || manifest.schemaVersion !== 2 ||
      !['application/vnd.oci.image.manifest.v1+json', 'application/vnd.docker.distribution.manifest.v2+json'].includes(manifest.mediaType) ||
      !Array.isArray(manifest.layers) || !manifest.layers.length || manifest.config?.digest !== config) {
    throw new Error('Registry manifest does not match the tested site configuration');
  }
}

async function push(options) {
  const { candidate, config, version } = metadata(options);
  const run = options.docker || docker;
  await assertMain(options);
  const labels = JSON.parse(run('image', 'inspect', 'sc-site:validation', '--format', '{{json .Config.Labels}}'));
  if (labels['org.opencontainers.image.revision'] !== options.context.sha ||
      labels['org.opencontainers.image.version'] !== version) throw new Error('Site image metadata mismatch');
  run('image', 'tag', 'sc-site:validation', candidate);
  run('push', candidate);
  const hash = resolveManifest(run, candidate);
  verifyManifest(run, hash, config);
  return hash;
}

async function optional(apiCall) {
  try { return (await apiCall()).data; } catch (e) {
    if (e.status === 404) return null;
    throw e;
  }
}

// The existing package is publicly readable even when GHCR creates the new
// package as private. Verify an anonymous registry read independently of the
// publishing account and never send repository credentials to the token URL.
async function publicMirror(version, hash, request) {
  const params = new URLSearchParams({ service: 'ghcr.io', scope: 'repository:' + repository + ':pull' });
  const auth = await request('https://ghcr.io/token?' + params, { redirect: 'error', signal: AbortSignal.timeout(15000) });
  if (!auth.ok) throw new Error('Public mirror authentication failed');
  const { token } = await auth.json();
  if (!token) throw new Error('Missing anonymous registry token');
  const response = await request('https://ghcr.io/v2/' + repository + '/manifests/site-' + version, {
    redirect: 'error', signal: AbortSignal.timeout(15000), headers: {
      Authorization: 'Bearer ' + token,
      Accept: 'application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json',
    },
  });
  if (!response.ok || response.headers.get('docker-content-digest') !== hash ||
      'sha256:' + createHash('sha256').update(await response.text()).digest('hex') !== hash) {
    throw new Error('Public mirror could not be verified anonymously');
  }
}

async function publish(options) {
  const { github, context, env = process.env } = options;
  const { tag, short, version, body, config } = metadata(options);
  const { repo, sha } = context;
  const run = options.docker || docker;
  const hash = digest(env.SITE_DIGEST);
  const ref = image + '@' + hash;
  const { git, repos } = github.rest;
  const readTag = () => git.getRef({ ...repo, ref: 'tags/' + tag });
  const readRelease = () => repos.getReleaseByTag({ ...repo, tag });
  const matches = release => release.tag_name === tag && release.published_at &&
    !release.draft && !release.prerelease && release.body?.replace(/\r/g, '').trim() === body;

  await assertMain(options);
  verifyManifest(run, hash, config);
  const previous = await optional(readTag);
  const release = await optional(readRelease);
  if (previous && (previous.object.type !== 'commit' || previous.object.sha !== sha)) {
    throw new Error('Refusing to move existing site tag');
  }
  if (release && (!previous || !matches(release))) throw new Error('Conflicting site release');

  // Only this site-prefixed alias may be created in the existing package.
  // Check every immutable alias before touching any of them. The only moving
  // tag is the new site package's main.
  const mirror = 'ghcr.io/' + repository + ':site-' + version;
  const aliases = [mirror, image + ':' + short, image + ':' + version];
  const current = aliases.map(alias => resolveManifest(run, alias, true));
  if (current.some(value => value && value !== hash)) throw new Error('Existing site image differs. Increment public-site/VERSION');
  for (const [i, alias] of [...aliases, image + ':main'].entries()) {
    if (current[i] !== hash) {
      await assertMain(options);
      run('buildx', 'imagetools', 'create', '--prefer-index=false', '--tag', alias, ref);
      if (resolveManifest(run, alias) !== hash) throw new Error('Incorrect digest for ' + alias);
    }
    if (alias === mirror) await publicMirror(version, hash, options.request || fetch);
  }
  if (!previous) {
    await assertMain(options);
    await git.createRef({ ...repo, ref: 'refs/tags/' + tag, sha });
  }
  if ((await readTag()).data.object.sha !== sha) throw new Error('Site Git tag mismatch');
  if (!release) {
    await assertMain(options);
    await repos.createRelease({ ...repo, tag_name: tag, target_commitish: sha,
      name: 'Sovereign Conquest public site ' + version, body, draft: false, prerelease: false, make_latest: 'false' });
  }
  if (!matches((await readRelease()).data)) throw new Error('Unverified site release notes');
  return { tag, ref, mirror };
}

module.exports = { push, publish };
