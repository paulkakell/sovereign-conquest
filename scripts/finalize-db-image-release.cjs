'use strict';

const { finalizeVersion } = require('./finalize-toolchain-release.cjs');
const VERSION = '01.09.01';
const PREVIOUS_SHA = 'e3995197e91ff23140719cbdca14d6956b888a5f';

async function finalize(options) {
  const trigger = options.context.payload.workflow_run;
  // Scheduled rebuilds refresh moving aliases, never the numbered pair.
  if (trigger?.name !== 'Publish GHCR Image' || trigger.path !== '.github/workflows/publish-ghcr.yml' ||
      trigger.head_sha !== options.context.sha || !['push', 'workflow_dispatch'].includes(trigger.event)) {
    throw new Error('A validated application and database publication is required');
  }
  const result = await finalizeVersion(options, VERSION, 'v01.09.00', PREVIOUS_SHA);
  if (result.skipped) throw new Error(result.skipped);
  return result;
}

module.exports = finalize;
module.exports.VERSION = VERSION;
module.exports.PREVIOUS_SHA = PREVIOUS_SHA;
