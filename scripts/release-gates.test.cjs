'use strict';
const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const { join } = require('node:path');
const test = require('node:test');
const { waitForChecks, required } = require('./release-gates.cjs');

function fixture(options = {}) {
  const context = { repo: { owner: 'paulkakell', repo: 'sovereign-conquest' },
    sha: 'a'.repeat(40), ref: 'refs/heads/main', eventName: 'push' };
  const runs = required.map(([name, path], id) => ({ name, path, id, run_attempt: 1,
    head_repository: { full_name: 'paulkakell/sovereign-conquest' },
    head_branch: 'main', head_sha: context.sha, event: 'push', status: 'completed', conclusion: 'success' }));
  const main = { sha: context.sha };
  const github = { rest: { actions: {}, repos: {
    getBranch: async () => ({ data: { commit: main } }),
  } }, paginate: async () => runs };
  const run = sleep => waitForChecks({ github, context, core: { info() {} }, attempts: 2,
    sleep: sleep || (async () => {}), ...options });
  const site = { ...runs[0], id: 4, name: 'Public site', path: '.github/workflows/public-site.yml' };
  return { context, runs, main, run, site };
}

test('game and site publishers cover the same main pushes and only the game waits for the site', () => {
  const read = file => readFileSync(join(__dirname, '../.github/workflows', file), 'utf8').replaceAll('\r\n', '\n');
  const game = read('publish-ghcr.yml');
  const site = read('public-site.yml');
  assert.match(site, /^name: Public site$/m);
  function pushPaths(workflow) {
    const push = workflow.match(/^  push:\n((?:    .*\n)+)/m)?.[1];
    assert.match(push, /^    branches: \[main\]$/m);
    const paths = push.split('    paths:\n')[1];
    return Array.from(paths.matchAll(/^      - ['"]?([^'"\s]+)['"]?$/gm), m => m[1]).sort();
  }
  const paths = pushPaths(game);
  assert.deepEqual(pushPaths(site), paths);
  for (const path of ['VERSION', 'public-site/**', 'go.mod', 'version.go', 'server/**', 'web/**']) {
    assert.ok(paths.includes(path), path);
  }
  assert.match(game, /await waitForChecks\(\{ github, context, core, requireSite: true \}\)/);
  assert.match(site, /await waitForChecks\(\{ github, context, core \}\)/);
});

test('both scheduled refreshes and pushes require matching validation', async () => {
  for (const event of ['push', 'schedule', 'workflow_dispatch']) {
    const { context, runs, run } = fixture();
    context.eventName = event;
    runs[0].status = 'in_progress';
    await run(async () => { runs[0].status = 'completed'; });
  }
});
test('the site publisher can finish before the game publisher', async () => {
  const { runs, run, site } = fixture();
  runs.push({ ...site, status: 'in_progress' });
  await run();
});
test('scheduled game refreshes need only the shared checks', async () => {
  const { context, runs, run, site } = fixture({ requireSite: true });
  context.eventName = 'schedule';
  runs.push({ ...site, conclusion: 'failure' });
  await run();
  runs[0].conclusion = 'failure';
  await assert.rejects(run(), /CI has not passed/);
});
for (const event of ['push', 'workflow_dispatch']) {
  test(event + ' publication waits for the same commit on the public site', async () => {
    const { context, runs, run, site } = fixture({ requireSite: true });
    context.eventName = event;
    runs.push({ ...site, head_sha: 'f'.repeat(40) }, { ...site, event: 'pull_request' },
      { ...site, path: 'wrong.yml' }, { ...site, head_repository: { full_name: 'other/repo' } });
    await assert.rejects(run(), /Timed out/);
    runs.push({ ...site, event });
    await run();
    runs.push({ ...site, event, run_attempt: 2, conclusion: 'failure' });
    await assert.rejects(run(), /Public site has not passed/);
  });
}
test('the game allows extra time for site validation and publication', async () => {
  const { runs, run, site } = fixture({ requireSite: true, attempts: undefined });
  let polls = 0;
  await run(async ms => {
    assert.equal(ms, 15000);
    if (++polls === 60) runs.push(site);
  });
  assert.equal(polls, 60);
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
