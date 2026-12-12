'use strict';

const {execFileSync} = require('node:child_process');

// Closed list of dependency changes integrated or superseded in 01.09.00.
// No prefix matching. Changes to any reviewed SHA require separate review.
const reviewed = [
  [35,'dependabot/docker/web/nginx-1.29-alpine','dfcfcb4c7aaad965de22b85748e9136ff447bec6'],
  [36,'dependabot/github_actions/actions/github-script-9','85136884b91fe617741e547c5fdc6947dd842eee'],
  [40,'dependabot/go_modules/server/github.com/go-chi/chi/v5-5.5.0','ad478ded9774ac13b3f43259170a23849ca2c523'],
  [46,'dependabot/docker/golang-1.27.4-alpine3.24','33fcc8620b495341766b847b963c3bc376abab36'],
  [47,'dependabot/docker/server/golang-1.27.4-alpine3.24','a0c552cb7e1709ad84c5c999cc862564722ad1b2'],
  [50,'dependabot/go_modules/server/golang.org/x/crypto-0.60.0','da78b70f86b50509d1f0136eb515756da44f7316'],
];

function removeExact(name, sha) {
  const ref = 'refs/heads/' + name;
  // Git checks the expected object under the ref lock, closing the window
  // between the API read and deletion. Never place credentials in argv.
  const options = {stdio:'inherit',env:{...process.env, GIT_TERMINAL_PROMPT:'0'}};
  execFileSync('git', ['-c','credential.helper=!gh auth git-credential','push',
    '--force-with-lease=' + ref + ':' + sha, 'https://github.com/paulkakell/sovereign-conquest.git', ':' + ref], options);
}

async function retire({github,context,core}, remove = removeExact) {
  const {repo,sha,payload} = context;
  const trigger = payload.workflow_run;
  const full = 'paulkakell/sovereign-conquest';
  if (repo.owner+'/'+repo.repo !== full || trigger?.head_repository?.full_name !== full ||
      trigger.event !== 'workflow_run' || trigger.path !== '.github/workflows/finalize-release-01.09.00.yml' ||
      trigger.head_branch !== 'main' || trigger.conclusion !== 'success' || trigger.head_sha !== sha ||
      !/^[a-f0-9]{40}$/.test(sha)) throw new Error('Invalid release trigger');
  const {repos,git,pulls}=github.rest;
  const tag='v01.09.00';
  const release=(await repos.getReleaseByTag({...repo,tag})).data;
  const published=(await git.getRef({...repo,ref:'tags/'+tag})).data.object;
  if(release.tag_name!==tag || release.draft || release.prerelease || !release.published_at ||
      published.type!=='commit' || published.sha!==sha) throw new Error('Release mismatch');
  const commit=(await repos.getCommit({...repo,ref:sha})).data;
  if(commit.parents.length!==2 || commit.parents[0].sha!=='7634827035ac34c9aa3a97f1c76c7acbe08b3135') {
    throw new Error('Expected merge from the reviewed previous release');
  }
  const open=await github.paginate(pulls.list,{...repo,state:'open',per_page:100});
  const removed=[];
  for(const [number,branch,expected] of [...reviewed,[0,'roadmap/01.09.00',commit.parents[1].sha]]) {
    if (branch==='main' || !/^[a-f0-9]{40}$/.test(expected)) throw new Error('Invalid reviewed ref');
    let current;
    try {current=(await repos.getBranch({...repo,branch})).data;}
    catch(e) {if(e.status===404) continue; throw e;}
    if(current.protected || current.commit.sha!==expected ||
        open.some(p=>p.base.ref===branch || (p.head.ref===branch && (p.number!==number ||
          p.head.sha!==expected || p.head.repo?.full_name!==full || p.user?.login!=='dependabot[bot]')))){
      core.warning('Retained protected, repurposed or changed branch '+branch);
      continue;
    }
    const main=(await repos.getBranch({...repo,branch:'main'})).data;
    if(main.commit.sha!==sha) throw new Error('Main moved after release');
    try { await remove(branch,expected); }
    catch (error) {
      // Dependabot may retire its own branch between the read and leased push.
      try { await repos.getBranch({...repo,branch}); }
      catch (check) { if(check.status===404) continue; throw check; }
      throw error;
    }
    removed.push(branch);
    core.info('Retired '+branch+' at '+expected);
  }
  return removed;
}
module.exports=retire;
