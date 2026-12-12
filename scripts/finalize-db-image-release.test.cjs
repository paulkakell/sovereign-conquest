'use strict';

const assert = require('node:assert/strict');
const test = require('node:test');
const finalize = require('./finalize-db-image-release.cjs');
const { REQUIRED_WORKFLOWS } = require('./finalize-toolchain-release.cjs');

function fixture() {
  const sha = 'a'.repeat(40);
  const repo = { owner: 'paulkakell', repo: 'sovereign-conquest' };
  const runs = REQUIRED_WORKFLOWS.map(([name, path], id) => ({
    id, name, path, head_sha: sha, head_branch: 'main', status: 'completed', event: 'push',
    conclusion: 'success', head_repository: { full_name: 'paulkakell/sovereign-conquest' },
  }));
  const trigger = { ...runs.find(run => run.name === 'Publish GHCR Image') };
  const tags = new Map([['tags/v01.09.00', 'e3995197e91ff23140719cbdca14d6956b888a5f']]);
  const files = { VERSION: '01.09.01', 'docs/RELEASE_NOTES_01.09.01.md': 'Packaged PostgreSQL' };
  const writes = [];
  let release;
  const missing = () => { throw Object.assign(new Error('Not found'), { status: 404 }); };
  const github = {
    paginate: async () => runs,
    rest: {
      actions: {},
      repos: {
        getBranch: async () => ({ data: { commit: { sha } } }),
        getContent: async ({ path, ref }) => {
          assert.equal(ref, sha);
          return { data: { type: 'file', encoding: 'base64', content: Buffer.from(files[path]).toString('base64') } };
        },
        getReleaseByTag: async () => release ? { data: release } : missing(),
        createRelease: async args => {
          assert.equal(args.tag_name, 'v01.09.01');
          assert.equal(args.target_commitish, sha);
          assert.equal(args.body, files['docs/RELEASE_NOTES_01.09.01.md']);
          release = args;
          writes.push('release');
        },
      },
      git: {
        getRef: async ({ ref }) => tags.has(ref) ? { data: { object: { type: 'commit', sha: tags.get(ref) } } } : missing(),
        createRef: async ({ ref, sha }) => {
          assert.equal(ref, 'refs/tags/v01.09.01');
          tags.set(ref.slice(5), sha);
          writes.push('tag');
        },
      },
    },
  };
  const context = { repo, sha, payload: { workflow_run: trigger } };
  return { tags, trigger, runs, files, writes, run: () => finalize({ github, context, core: { info() {} } }) };
}

test('release 01.09.01 preserves the previous tag and publishes the exact notes once', async () => {
  const f = fixture();
  await f.run();
  await f.run();
  assert.deepEqual(f.writes, ['tag', 'release']);
  assert.equal(f.tags.get('tags/v01.09.00'), finalize.PREVIOUS_SHA);
  assert.equal(f.tags.get('tags/v01.09.01'), f.trigger.head_sha);
});

test('release 01.09.01 rejects a refresh, a mismatched publication or incomplete validation', async () => {
  for (const alter of [
    f => { f.trigger.event = 'schedule'; },
    f => { f.trigger.path = '.github/workflows/public-site.yml'; },
    f => { f.trigger.head_sha = 'b'.repeat(40); },
    f => { f.trigger.head_repository.full_name = 'someone/fork'; },
    f => { f.files.VERSION = '01.09.02'; },
    f => f.tags.delete('tags/v01.09.00'),
    f => f.tags.set('tags/v01.09.01', 'c'.repeat(40)),
    ...REQUIRED_WORKFLOWS.map(([name]) => f => { f.runs.find(r => r.name === name).conclusion = 'failure'; }),
  ]) {
    const f = fixture();
    alter(f);
    await assert.rejects(f.run);
    assert.deepEqual(f.writes, []);
  }
});
