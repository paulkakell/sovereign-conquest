'use strict';
const assert = require('node:assert/strict');
const test = require('node:test');
const { waitForChecks, required } = require('./release-gates.cjs');

function fixture() {
  const context = { repo: { owner: 'paulkakell', repo: 'sovereign-conquest' },
    sha: 'a'.repeat(40), ref: 'refs/heads/main', eventName: 'push' };
  const runs = required.map(([name, path], id) => ({ name, path, id, run_attempt: 1,
    head_repository: { full_name: 'paulkakell/sovereign-conquest' },
    head_branch: 'main', head_sha: context.sha, event: 'push', status: 'completed', conclusion: 'success' }));
  const main = { sha: context.sha };
  const github = { rest: { actions: {}, repos: {
    getBranch: async () => ({ data: { commit: main } }),
  } }, paginate: async () => runs };
  const run = sleep => waitForChecks({ github, context, core: { info() {} }, attempts: 2, sleep: sleep || (async () => {}) });
  return { context, runs, main, run };
}

test('both scheduled refreshes and pushes require matching validation', async () => {
  for (const event of ['push', 'schedule', 'workflow_dispatch']) {
    const { context, runs, run } = fixture();
    context.eventName = event;
    runs[0].status = 'in_progress';
    await run(async () => { runs[0].status = 'completed'; });
  }
});
for (const [key, value] of Object.entries({ head_repository: { full_name: 'other/repo' },
    head_branch: 'other', head_sha: 'b'.repeat(40), event: 'pull_request', conclusion: 'failure',
    path: 'untrusted.yml', status: 'queued' })) {
  test('block promotion with ' + key + ' mismatch', async () => {
    const { runs, run } = fixture();
    runs[0][key] = value;
    await assert.rejects(run());
  });
}
test('old success cannot hide failed rerun', async () => {
  const { runs, run } = fixture();
  runs.push({ ...runs[1], run_attempt: 2, conclusion: 'failure' });
  await assert.rejects(run(), /Build Validation/);
});
test('main cannot advance before promotion', async () => {
  const { main, run } = fixture();
  main.sha = 'b'.repeat(40);
  await assert.rejects(run(), /moved/);
});
