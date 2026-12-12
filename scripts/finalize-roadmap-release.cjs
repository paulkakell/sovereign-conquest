'use strict';

const { finalizeVersion } = require('./finalize-toolchain-release.cjs');
const VERSION = '01.09.00';
const PREVIOUS_SHA = '7634827035ac34c9aa3a97f1c76c7acbe08b3135';

async function finalize(options) {
  const trigger = options.context.payload.workflow_run;
  if (trigger?.name !== 'Publish GHCR Image' || trigger.path !== '.github/workflows/publish-ghcr.yml' ||
      !['push', 'workflow_dispatch'].includes(trigger.event)) {
    throw new Error('A validated release image publication is required');
  }
  const result = await finalizeVersion(options, VERSION, 'v01.07.01', PREVIOUS_SHA);
  // A completion of this workflow may authorize post-release housekeeping.
  // Its success must always mean a real tag and non-draft release were verified.
  if (result.skipped) throw new Error(result.skipped);
  return result;
}

module.exports = finalize;
module.exports.VERSION = VERSION;
module.exports.PREVIOUS_SHA = PREVIOUS_SHA;
