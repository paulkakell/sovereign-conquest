'use strict';

const { execFileSync } = require('node:child_process');
const { finalizeVersion } = require('./finalize-toolchain-release.cjs');

const anchor = 'v01.10.00';
const anchorSha = '0d7889885ad2aab61c95466a7876547641d1648f';
const versionPattern = /^\d{2}\.\d{2}\.\d{2}$/;
const readGit = (...args) => execFileSync('git', args, { encoding: 'utf8' }).trim();

module.exports = async function finalize(options, git = readGit) {
  const trigger = options.context.payload.workflow_run;
  if (trigger?.name !== 'Publish GHCR Image' || trigger.path !== '.github/workflows/publish-ghcr.yml' ||
      trigger.head_sha !== options.context.sha || trigger.head_sha !== git('rev-parse', 'HEAD')) {
    throw new Error('Expected the validated GHCR publication commit');
  }
  const version = git('show', 'HEAD:VERSION');
  if (!versionPattern.test(version) || 'v' + version <= anchor) throw new Error('Invalid unified release version');

  // Starting at the first parent excludes the current tag on retries. Only numbered
  // game tags on main count, even if a merged branch has a more recent tag.
  const previous = git('describe', '--tags', '--first-parent', '--abbrev=0',
    '--match', 'v[0-9][0-9].[0-9][0-9].[0-9][0-9]', 'HEAD^');
  if (!/^v\d{2}\.\d{2}\.\d{2}$/.test(previous) || previous < anchor || previous >= 'v' + version) {
    throw new Error('Release must advance the previous game version');
  }
  const sha = git('rev-parse', '--verify', previous + '^{commit}');
  if (!/^[a-f0-9]{40}$/.test(sha) || (previous === anchor && sha !== anchorSha) ||
      'v' + git('show', sha + ':VERSION') !== previous) {
    throw new Error('Previous release does not match its source');
  }
  const result = await finalizeVersion({ ...options, unified: true }, version, previous, sha);
  if (result.skipped) throw new Error(result.skipped);
  return result;
};
