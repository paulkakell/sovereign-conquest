'use strict';

// Only trusted branch builds of the actual commit count. The same commit can
// have pull request runs and old successful runs followed by unsuccessful reruns.
const required = [
  ['CI', '.github/workflows/ci.yml'],
  ['Build Validation', '.github/workflows/build-validation.yml'],
  ['Database Startup', '.github/workflows/db-startup.yml'],
];
async function waitForChecks({ github, context, core, attempts = 60, sleep = ms => new Promise(r => setTimeout(r, ms)) }) {
  const { repo, sha, ref, eventName } = context;
  const full = repo.owner + '/' + repo.repo;
  if (full !== 'paulkakell/sovereign-conquest' || ref !== 'refs/heads/main' ||
      !/^[0-9a-f]{40}$/.test(sha) || !['push', 'schedule', 'workflow_dispatch'].includes(eventName)) {
    throw new Error('Publication requires the trusted default branch');
  }
  for (let i = 0; i < attempts; i++) {
    const runs = await github.paginate(github.rest.actions.listWorkflowRunsForRepo, {
      ...repo, head_sha: sha, branch: 'main', per_page: 100,
    });
    const pending = [];
    for (const [name, path] of required) {
      const latest = runs.filter(r => r.name === name && r.path === path &&
        r.head_branch === 'main' && r.head_sha === sha && r.head_repository?.full_name === full &&
        ['push', 'workflow_dispatch'].includes(r.event))
        .sort((a, b) => b.id - a.id || b.run_attempt - a.run_attempt)[0];
      if (!latest || latest.status !== 'completed') pending.push(name);
      else if (latest.conclusion !== 'success') throw new Error(name + ' has not passed on main');
    }
    const main = await github.rest.repos.getBranch({ ...repo, branch: 'main' });
    if (main.data.commit.sha !== sha) throw new Error('Main moved during validation');
    if (!pending.length) return;
    core.info('Waiting for ' + pending.join(', '));
    if (i + 1 < attempts) await sleep(15000);
  }
  throw new Error('Timed out waiting for validation on this commit');
}

module.exports = { waitForChecks, required };
