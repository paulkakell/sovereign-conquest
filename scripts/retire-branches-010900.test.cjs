'use strict';
const test=require('node:test');
const assert=require('node:assert/strict');
const retire=require('./retire-branches-010900.cjs');

function fixture(){
  const sha='c'.repeat(40), head='d'.repeat(40), full='paulkakell/sovereign-conquest';
  const state={refs:{main:{commit:{sha}},'roadmap/01.09.00':{commit:{sha:head}},
      'unrelated':{commit:{sha:head}},
      'dependabot/docker/web/nginx-1.29-alpine':{commit:{sha:'dfcfcb4c7aaad965de22b85748e9136ff447bec6'}}},
    tag:{type:'commit',sha},release:{tag_name:'v01.09.00',draft:false,prerelease:false,published_at:'today'},
    parents:[{sha:'7634827035ac34c9aa3a97f1c76c7acbe08b3135'},{sha:head}],open:[],removed:[]};
  const trigger={head_repository:{full_name:full},event:'workflow_run',path:'.github/workflows/finalize-release-01.09.00.yml',head_branch:'main',conclusion:'success',head_sha:sha};
  const github={paginate:async()=>state.open,rest:{git:{getRef:async()=>({data:{object:state.tag}})},pulls:{},repos:{
    getReleaseByTag:async()=>({data:state.release}),getCommit:async()=>({data:{parents:state.parents}}),
    getBranch:async({branch})=>{if(!state.refs[branch]) throw Object.assign(new Error(),{status:404});return {data:state.refs[branch]};}
  }}};
  const run=()=>retire({github,core:{warning(){},info(){}},context:{sha,repo:{owner:'paulkakell',repo:'sovereign-conquest'},payload:{workflow_run:trigger}}},
    (name,expected)=>{
      assert.equal(state.refs[name].commit.sha,expected);
      if(state.fail===name){
        if(state.gone) delete state.refs[name];
        throw new Error('Lease rejected');
      }
      state.removed.push(name);
    });
  return {state,run,trigger};
}
test('retire only reviewed tips and merged second parent',async()=>{
  const {run}=fixture();
  assert.deepEqual(await run(),['dependabot/docker/web/nginx-1.29-alpine','roadmap/01.09.00']);
});
test('continue after a concurrent deletion only if the branch is gone',async()=>{
  const {state,run}=fixture();
  state.fail='dependabot/docker/web/nginx-1.29-alpine';
  await assert.rejects(run,/Lease rejected/);
  assert.deepEqual(state.removed,[]);
  state.gone=true;
  assert.deepEqual(await run(),['roadmap/01.09.00']);
});
test('preserve changed, protected and reused branches',async()=>{
  const {state,run}=fixture();
  state.refs['roadmap/01.09.00'].protected=true;
  const name='dependabot/docker/web/nginx-1.29-alpine';
  state.open=[{base:{ref:name}}];
  assert.deepEqual(await run(),[]);
  state.open=[];
  state.refs[name].commit.sha='e'.repeat(40);
  assert.deepEqual(await run(),[]);
});
test('do not retire refs for invalid releases',async()=>{
  for(const mutate of [
    f=>{f.state.tag.sha='f'.repeat(40);}, f=>{f.state.release.draft=true;},
    f=>{f.state.refs.main.commit.sha='0'.repeat(40);},f=>{f.trigger.conclusion='failure';},
    f=>{f.trigger.head_repository.full_name='fork/repo';},f=>{f.state.parents.pop();}
  ]){
    const f=fixture();mutate(f);
    await assert.rejects(f.run);
    assert.deepEqual(f.state.removed,[]);
  }
});
