'use strict';

const assert = require('node:assert/strict');
const test = require('node:test');
const { createHash } = require('node:crypto');
const { push, publish } = require('./site-release.cjs');

const sha = 'a'.repeat(40);
const image = 'ghcr.io/paulkakell/sovereign-conquest-site';
const mirror = 'ghcr.io/paulkakell/sovereign-conquest:site-01.00.00';
const config = 'sha256:' + 'b'.repeat(64);
const raw = JSON.stringify({ schemaVersion: 2, mediaType: 'application/vnd.oci.image.manifest.v1+json',
  layers: [{ size: 123 }], config: { digest: config } });
const hash = 'sha256:' + createHash('sha256').update(raw).digest('hex');
const missing = () => { throw Object.assign(new Error('missing'), { status: 404 }); };

function fixture() {
  const state = { main: sha, tag: null, release: null, aliases: new Map(), writes: [],
    raw, version: '01.00.00', notes: '# Site notes' };
  const context = { repo: { owner: 'paulkakell', repo: 'sovereign-conquest' },
    ref: 'refs/heads/main', eventName: 'push', sha };
  const env = { IMAGE: image, GITHUB_RUN_ID: '42', GITHUB_RUN_ATTEMPT: '3',
    SITE_CONFIG: config, SITE_VERSION: state.version, SITE_DIGEST: hash };
  const git = {
    getRef: async ({ref}) => {
      assert.equal(ref, 'tags/site-v01.00.00');
      return state.tag ? { data: { object: { type: 'commit', sha: state.tag } } } : missing();
    },
    createRef: async ({ref, sha}) => {
      assert.equal(ref, 'refs/tags/site-v01.00.00');
      state.tag = sha;
      state.writes.push('tag');
    },
  };
  const repos = {
    getBranch: async () => ({data: {commit: {sha: state.main}}}),
    getReleaseByTag: async () => state.release ? {data: state.release} : missing(),
    createRelease: async args => {
      state.release = { ...args, published_at: '2026-12-12T00:00:00Z' };
      state.writes.push('release');
    },
  };
  const docker = (...args) => {
    if (args[0] === 'image' && args[1] === 'inspect') return JSON.stringify({
      'org.opencontainers.image.version': state.version,
      'org.opencontainers.image.revision': sha,
    });
    if (args[0] === 'image' && args[1] === 'tag') return;
    if (args[0] === 'push') {
      state.aliases.set(args[1], hash);
      state.writes.push(args[1]);
      return;
    }
    assert.deepEqual(args.slice(0, 2), ['buildx', 'imagetools']);
    if (args[2] === 'create') {
      assert.deepEqual(args.slice(3, 5), ['--prefer-index=false', '--tag']);
      assert.equal(args[6], image + '@' + hash);
      state.writes.push(args[5]);
      state.aliases.set(args[5], state.badAlias ? config : hash);
      return;
    }
    assert.equal(args[2], 'inspect');
    if (args[4] === '--raw') {
      assert.equal(args[3], image + '@' + hash);
      return state.raw;
    }
    if (!state.aliases.has(args[3])) {
      throw Object.assign(new Error('registry probe'), {
        stderr: state.probeError || 'ERROR: ' + args[3] + ': not found\n' });
    }
    return JSON.stringify({ digest: state.aliases.get(args[3]) });
  };
  const read = path => {
    if (path === 'public-site/VERSION') return state.version;
    assert.equal(path, 'docs/RELEASE_NOTES_site_01.00.00.md');
    return state.notes;
  };
  const request = async (url, options) => {
    assert.equal(options.redirect, 'error');
    if (url.startsWith('https://ghcr.io/token?')) {
      assert.equal(options.headers, undefined);
      assert.equal(new URL(url).searchParams.get('scope'), 'repository:paulkakell/sovereign-conquest:pull');
      return { ok: true, json: async () => ({ token: 'anonymous' }) };
    }
    assert.equal(url, 'https://ghcr.io/v2/paulkakell/sovereign-conquest/manifests/site-01.00.00');
    assert.equal(options.headers.Authorization, 'Bearer anonymous');
    return { ok: !state.privateMirror, headers: { get: () => state.aliases.get(mirror) },
      text: async () => state.anonymousBody || raw };
  };
  return { state, options: { context, github: { rest: { repos, git } }, env, docker, read, request } };
}

test('site promotion uses one verified manifest and never replaces the game release', async () => {
  const { state, options } = fixture();
  assert.equal(await push(options), hash);
  assert.deepEqual(await publish(options), {tag: 'site-v01.00.00', ref: image + '@' + hash, mirror});
  assert.deepEqual(state.writes, [image + ':sha-aaaaaaaaaaaa-42-3', mirror, image + ':sha-aaaaaaaaaaaa',
    image + ':01.00.00', image + ':main', 'tag', 'release']);
  assert.equal(state.release.make_latest, 'false');
  assert.equal(state.release.target_commitish, sha);
  assert.equal(state.release.body, state.notes);
  state.writes.length = 0;
  await publish(options);
  assert.deepEqual(state.writes, [image + ':main']);
});

for (const [name, change] of [
  ['pull request', (s, o) => { o.context.eventName = 'pull_request'; }],
  ['foreign repository', (s, o) => { o.context.repo.owner = 'other'; }],
  ['feature branch', (s, o) => { o.context.ref = 'refs/heads/other'; }],
  ['stale main', s => { s.main = 'e'.repeat(40); }],
  ['bad version', s => { s.version = '1.0.0'; }],
  ['absent notes', s => { s.notes = ' '; }],
  ['wrong manifest bytes', s => { s.raw += ' '; }],
  ['wrong configuration', (s, o) => { o.env.SITE_CONFIG = hash; }],
  ['game image', (s, o) => { o.env.IMAGE = 'ghcr.io/paulkakell/sovereign-conquest'; }],
  ['conflicting Git tag', s => { s.tag = 'f'.repeat(40); }],
  ['private draft', s => { s.tag = sha; s.release = {draft: true}; }],
  ['uncertain registry state', s => { s.probeError = 'ERROR: denied'; }],
  ['public mirror already claimed', s => { s.aliases.set(mirror, config); }],
  ['numbered alias already claimed', s => { s.aliases.set(image + ':01.00.00', config); }],
  ['source alias already claimed', s => { s.aliases.set(image + ':sha-aaaaaaaaaaaa', config); }],
  ['unexpected repository API error', (s, o) => { o.github.rest.git.getRef = async () => { throw new Error('403'); }; }],
]) {
  test('site blocks publication on ' + name, async () => {
    const { state, options } = fixture();
    change(state, options);
    await assert.rejects(publish(options));
    assert.deepEqual(state.writes, []);
  });
}

test('registry alias mismatch aborts before version tag or release', async () => {
  const { state, options } = fixture();
  state.badAlias = true;
  await assert.rejects(publish(options), /Incorrect digest/);
  assert.deepEqual(state.writes, [mirror]);
});


test('only the versioned site mirror is allowed in the existing game package', async () => {
  const { state, options } = fixture();
  await publish(options);
  assert.equal(state.aliases.get(mirror), hash);
  assert.deepEqual([...state.aliases.keys()].filter(key =>
    key.startsWith('ghcr.io/paulkakell/sovereign-conquest:')), [mirror]);
});

test('a private or altered mirror blocks public release', async () => {
  for (const bad of [{privateMirror: true}, {anonymousBody: raw + ' '}]) {
    const { state, options } = fixture();
    Object.assign(state, bad);
    await assert.rejects(publish(options), /anonymously/);
    assert.deepEqual(state.writes, [mirror]);
  }
});
