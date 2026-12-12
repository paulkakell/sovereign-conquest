'use strict';

const assert = require('node:assert/strict');
const test = require('node:test');
const fs = require('node:fs');
const vm = require('node:vm');
const read = path => fs.readFileSync(path, 'utf8');

test('the terminal accepts the examples in the player manual and public command reference', () => {
  const window = {};
  vm.runInNewContext(read('web/static/commands.js'), {window});
  const manual = read('docs/PLAYER_GUIDE.md');
  const reference = read('public-site/static/docs/index.html').split('<section id="commands">')[1].split('</section>')[0];
  const commands = new Set([
    ...Array.from(manual.matchAll(/`([^`\n]+)`/g), m => m[1]),
    ...Array.from(reference.matchAll(/<code>([^<]+)<\/code>/g), m => m[1]),
  ]);
  for (const name of ['ORE', 'ORGANICS', 'EQUIPMENT']) commands.delete(name);
  for (const action of ['SCAN', 'ROUTE', 'TRADE BUY ORE 3', 'TRADE SELL ORE 3', 'RANKINGS']) {
    assert.ok(commands.has(action), action);
  }
  for (const command of commands) {
    assert.doesNotThrow(() => window.SCCommands.parseCommandLine(command, 7), command);
  }
});

test('the walkthrough finalizer pins the previous release and rejects untrusted publications', async () => {
  const workflow = read('.github/workflows/finalize-release-01.10.00.yml');
  for (const guard of [
    "github.repository == 'paulkakell/sovereign-conquest'",
    "github.event.workflow_run.conclusion == 'success'",
    'github.event.workflow_run.head_sha == github.sha',
    'github.event.workflow_run.head_repository.full_name == github.repository',
    "github.event.workflow_run.path == '.github/workflows/publish-ghcr.yml'",
    '["push","workflow_dispatch"]',
  ]) assert.ok(workflow.includes(guard), guard);
  const publish = workflow.split('script: |')[1];
  const calls = [];
  const run = version => vm.runInNewContext('(async () => {' + publish + '})()', {
    github: {}, context: {}, core: {setFailed: assert.fail},
    require: module => {
      if (module === 'node:fs') return {readFileSync: () => version};
      assert.equal(module, './scripts/finalize-toolchain-release.cjs');
      return {finalizeVersion: async (_, ...args) => { calls.push(args); return {}; }};
    },
  });
  await run('01.09.01');
  await run('01.10.00\n');
  assert.deepEqual(calls, [['01.10.00', 'v01.09.01', 'fd424399046b06516b2f08d28ce7410406821220']]);
});
