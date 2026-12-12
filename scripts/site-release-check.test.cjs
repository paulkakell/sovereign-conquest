'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const { check } = require('./site-release-check.cjs');

const guide = 'public-site/static/docs/index.html';
const roadmap = 'public-site/static/roadmap/index.html';
function fixture(version, action) {
  return {
    VERSION: version,
    ['docs/RELEASE_NOTES_' + version + '.md']: '# Sovereign Conquest ' + version,
    'docs/ROADMAP.md': 'Release **' + version + '**',
    'server/internal/config/config.go': 'Version = "' + version + '"',
    'web/static/index.html': '<span id="ver">' + version + '</span>',
    'web/static/bug.html': '<div id="bugVersion">v' + version + '</div>',
    [guide]: '<section id="release"><h2>Release {{VERSION}}</h2><p>' + action + '</p></section>',
    [roadmap]: '<article><span>Available now</span>{{VERSION}}<p>' + action + '</p></article>',
  };
}
const old = fixture('01.10.01', 'Find a buyer');
const before = file => old[file];

test('every release includes a current guide, roadmap and matching portal', () => {
  const current = fixture('01.11.00', 'Choose a delivery job');
  check(file => current[file], before, true);
  check(before, before, false);
  assert.throws(() => check(before, before, true), /Advance VERSION/);
  for (const file of Object.keys(current)) {
    if (file === 'VERSION') continue;
    assert.throws(() => check(path => path === file ? old[path] || '' : current[path], before, true));
  }
});

for (const file of [guide, roadmap]) {
  test(file + ' rejects cosmetic updates and edits only to other sections', () => {
    const current = fixture('01.11.00', 'Choose a delivery job');
    current[file] = old[file].replace('Find a buyer', '  <b>Find a buyer</b> 01.11.00 <!-- new -->') +
      '<article>Planned improvements</article>';
    assert.throws(() => check(path => current[path], before), /Update the current release/);
  });
}
