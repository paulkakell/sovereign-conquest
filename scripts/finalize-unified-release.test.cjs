'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const finalize = require('./finalize-unified-release.cjs');

const head = 'a'.repeat(40);
const anchor = '0d7889885ad2aab61c95466a7876547641d1648f';
const missing = () => { throw Object.assign(new Error('Not found'), { status: 404 }); };

function fixture(version = '01.10.01', previous = 'v01.10.00', previousSha = anchor) {
  const runs = [
    ['CI', 'ci'], ['Build Validation', 'build-validation'], ['Database Startup', 'db-startup'],
    ['Publish GHCR Image', 'publish-ghcr'], ['Public site', 'public-site'],
  ].map(([name, file], id) => ({
    id, name, path: '.github/workflows/' + file + '.yml', head_branch: 'main', head_sha: head,
    head_repository: { full_name: 'paulkakell/sovereign-conquest' },
    event: 'push', status: 'completed', conclusion: 'success', run_attempt: 1,
  }));
  const trigger = { ...runs[3] };
  const context = { repo: { owner: 'paulkakell', repo: 'sovereign-conquest' },
    sha: head, payload: { workflow_run: trigger } };
  const state = { runs, trigger, main: head, writes: [], notes: '# Shared release\n\nPilot guide',
    tags: new Map([['tags/' + previous, previousSha]]), release: null };
  const git = (...args) => {
    const commands = new Map([
      ['rev-parse HEAD', head], ['show HEAD:VERSION', version],
      ['describe --tags --first-parent --abbrev=0 --match v[0-9][0-9].[0-9][0-9].[0-9][0-9] HEAD^', previous],
      ['rev-parse --verify ' + previous + '^{commit}', previousSha],
      ['show ' + previousSha + ':VERSION', previous.slice(1)],
    ]);
    assert.ok(commands.has(args.join(' ')), args.join(' '));
    return commands.get(args.join(' '));
  };
  const github = {
    paginate: async (_, query) => {
      assert.equal(query.head_sha, head);
      assert.equal(query.branch, 'main');
      return runs;
    },
    rest: { actions: {}, git: {
      getRef: async ({ ref }) => state.tags.has(ref)
        ? { data: { object: { type: 'commit', sha: state.tags.get(ref) } } } : missing(),
      createRef: async ({ ref, sha }) => {
        assert.equal(ref, 'refs/tags/v' + version);
        assert.equal(sha, head);
        state.tags.set(ref.slice(5), sha);
        state.writes.push(ref);
      },
    }, repos: {
      getBranch: async () => ({ data: { commit: { sha: state.main } } }),
      getContent: async ({ ref, path }) => {
        assert.equal(ref, head);
        assert.ok(['VERSION', 'docs/RELEASE_NOTES_' + version + '.md'].includes(path));
        return { data: { type: 'file', encoding: 'base64',
          content: Buffer.from(path === 'VERSION' ? version : state.notes).toString('base64') } };
      },
      getReleaseByTag: async ({ tag }) => {
        assert.equal(tag, 'v' + version);
        return state.release ? { data: state.release } : missing();
      },
      createRelease: async args => {
        assert.equal(args.target_commitish, head);
        assert.equal(args.tag_name, 'v' + version);
        assert.equal(args.body, state.notes);
        state.release = { ...args, published_at: '2026-12-12T00:00:00Z' };
        state.writes.push(args.tag_name);
      },
    } },
  };
  state.run = () => finalize({ github, context, core: { info() {} } }, git);
  return state;
}

test('checkout of trusted main includes release history and excludes scheduled refreshes', () => {
  const workflow = readFileSync('.github/workflows/finalize-release.yml', 'utf8');
  for (const guard of [
    'workflows: [Publish GHCR Image]', "github.repository == 'paulkakell/sovereign-conquest'",
    "github.event.workflow_run.conclusion == 'success'", "github.event.workflow_run.head_branch == 'main'",
    'github.event.workflow_run.head_sha == github.sha', 'github.event.workflow_run.head_repository.full_name == github.repository',
    "github.event.workflow_run.path == '.github/workflows/publish-ghcr.yml'", '["push","workflow_dispatch"]',
    'ref: ${{ github.event.workflow_run.head_sha }}', 'fetch-depth: 0', 'persist-credentials: false',
    "require('./scripts/finalize-unified-release.cjs')", 'await finalize({ github, context, core })',
  ]) assert.ok(workflow.includes(guard), guard);
});

test('one shared tag and matching release survive retries and advance automatically', async () => {
  const first = fixture();
  assert.deepEqual(await first.run(), { version: '01.10.01', sha: head });
  first.release.body = first.notes.replace(/\n/g, '\r\n');
  await first.run();
  assert.deepEqual(first.writes, ['refs/tags/v01.10.01', 'v01.10.01']);
  const next = fixture('01.11.00', 'v01.10.01', 'b'.repeat(40));
  next.trigger.event = 'workflow_dispatch';
  next.runs[3].event = 'workflow_dispatch';
  next.runs.push({ ...next.runs[3], id: 99, event: 'schedule', conclusion: 'failure' });
  await next.run();
  assert.deepEqual(next.writes, ['refs/tags/v01.11.00', 'v01.11.00']);
});

test('all five checks must have trusted results on this main commit', async () => {
  for (const index of fixture().runs.keys()) {
    for (const change of [
      { event: 'schedule' }, { event: 'pull_request' }, { head_repository: { full_name: 'other/repo' } },
      { path: 'wrong.yml' }, { head_sha: 'c'.repeat(40) }, { status: 'queued' },
    ]) {
      const state = fixture();
      Object.assign(state.runs[index], change);
      await assert.rejects(state.run, /has not succeeded/);
      assert.deepEqual(state.writes, []);
    }
  }
});

test('no publication on missing or failed site runs, untrusted triggers, stale source or conflicts', async () => {
  for (const alter of [
    s => s.runs.pop(),
    s => s.runs.push({ ...s.runs[4], run_attempt: 2, conclusion: 'failure' }),
    s => { s.trigger.path = 'other.yml'; },
    s => { s.trigger.event = 'schedule'; },
    s => { s.main = 'c'.repeat(40); },
    s => s.tags.delete('tags/v01.10.00'),
    s => s.tags.set('tags/v01.10.01', 'b'.repeat(40)),
    s => { s.notes = ''; },
  ]) {
    const state = fixture();
    alter(state);
    await assert.rejects(state.run);
    assert.deepEqual(state.writes, []);
  }
  const retry = fixture();
  retry.tags.set('tags/v01.10.01', head);
  await retry.run();
  assert.deepEqual(retry.writes, ['v01.10.01']);
  retry.release.body = 'different release';
  await assert.rejects(retry.run, /Existing release/);
  assert.deepEqual(retry.writes, ['v01.10.01']);
});

test('reject malformed, reused and regressing versions or a moved transition tag', async () => {
  for (const state of [
    fixture('01.10.00'), fixture('01.1.9'), fixture('01.11.00', 'v01.11.00'),
    fixture('01.10.02', 'v01.11.00'), fixture('01.10.01', 'v01.10.00', 'd'.repeat(40)),
  ]) {
    await assert.rejects(state.run, /version|source/);
    assert.deepEqual(state.writes, []);
  }
});
