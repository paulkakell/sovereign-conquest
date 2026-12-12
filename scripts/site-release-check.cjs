'use strict';

const { execFileSync } = require('node:child_process');
const { readFileSync } = require('node:fs');

const guide = 'public-site/static/docs/index.html';
const roadmap = 'public-site/static/roadmap/index.html';
const versionPattern = /^\d{2}\.\d{2}\.\d{2}$/;
const git = (...args) => execFileSync('git', args, { encoding: 'utf8' }).trim();

// Compare the visible instructions for this release. Formatting, changed
// URLs, version stamps and work on a future milestone don't count as guidance.
function prose(html, pattern) {
  return (html.match(pattern)?.[1] || '').replace(/<!--[\s\S]*?-->/g, '')
    .replace(/<[^>]*>/g, ' ').replace(/{{VERSION}}|\d{2}\.\d{2}\.\d{2}/g, '')
    .replace(/\s+/g, ' ').trim();
}

function check(read, before, publishing = false) {
  const version = read('VERSION').trim();
  if (!versionPattern.test(version)) throw new Error('Invalid VERSION');
  const notes = 'docs/RELEASE_NOTES_' + version + '.md';
  for (const [file, marker] of [
    [notes, '# Sovereign Conquest ' + version],
    ['docs/ROADMAP.md', 'Release **' + version + '**'],
    ['server/internal/config/config.go', 'Version = "' + version + '"'],
    ['web/static/index.html', 'id="ver">' + version + '<'],
    ['web/static/bug.html', 'id="bugVersion">v' + version + '<'],
    [guide, '<section id="release">'],
    [roadmap, '<span>Available now</span>{{VERSION}}'],
  ]) {
    if (!read(file).includes(marker)) throw new Error(file + ' must include ' + marker);
  }
  if (!before) return;
  const previous = before('VERSION').trim();
  if (!versionPattern.test(previous) || version < previous || (publishing && version === previous)) {
    throw new Error('Advance VERSION before publishing a changed image');
  }
  if (version === previous) return;
  for (const [file, pattern] of [
    [guide, /<section id="release">([\s\S]*?)<\/section>/],
    [roadmap, /<article>([\s\S]*?)<\/article>/],
  ]) {
    const current = prose(read(file), pattern);
    if (!current || current === prose(before(file), pattern)) {
      throw new Error('Update the current release instructions in ' + file);
    }
  }
}

if (require.main === module) {
  let base = process.env.BASE_SHA;
  if (process.env.GITHUB_EVENT_NAME === 'workflow_dispatch') {
    base = git('rev-parse', 'HEAD^');
  }
  if (base && !/^[0-9a-f]{40}$/.test(base)) throw new Error('Invalid base commit');
  const publish = ['push', 'workflow_dispatch'].includes(process.env.GITHUB_EVENT_NAME);
  if (!base && publish) throw new Error('Missing base commit');
  check(file => readFileSync(file, 'utf8'), base && (file => git('show', base + ':' + file)), publish);
}

module.exports = { check };
