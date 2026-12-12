"use strict";

const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");
const { webcrypto } = require("node:crypto");

function fixture() {
  const db = new Map();
  const localStorage = {
    getItem: key => db.get(key), setItem: (key, value) => db.set(key, value), removeItem: key => db.delete(key),
  };
  const calls = [];
  const window = {};
  const fetch = async (path, options) => {
    calls.push({ path, options });
    return Response.json({
      logs: [{ message: "New log" }, { msg: "Legacy log" }],
      sector: { event: { title: "Solar flare", commodity: "ORE", description: "Resupply", price_percent: 70 } },
    });
  };
  for (const name of ["commands", "api"]) {
    vm.runInNewContext(fs.readFileSync(`web/static/${name}.js`, "utf8"), { window, localStorage, crypto: webcrypto, fetch, Headers });
  }
  return { db, calls, ...window.SCCommands, ...window.SCClient };
}

const examples = [
  ["move 3", { type: "MOVE", to: 3 }],
  ["trade sell ore 12", { type: "TRADE", action: "SELL", commodity: "ORE", quantity: 12 }],
  ["planet", { type: "PLANET", action: "INFO" }],
  ["planet colonize Little Terra", { type: "PLANET", action: "COLONIZE", name: "Little Terra" }],
  ["planet transfer Night Watch CONFIRM", { type: "PLANET", action: "TRANSFER", name: "Night Watch", text: "CONFIRM", to: 7 }],
  ["planet upgrade citadel", { type: "PLANET", action: "UPGRADE_CITADEL" }],
  ["corp say Mission complete.", { type: "CORP", action: "SAY", text: "Mission complete." }],
  ["corp role Ada officer", { type: "CORP", action: "ROLE", name: "Ada", text: "OFFICER" }],
  ["corp policy application", { type: "CORP", action: "POLICY", name: "APPLICATION" }],
  ["mine deploy 5", { type: "MINE", action: "DEPLOY", quantity: 5 }],
  ["mine sweep", { type: "MINE", action: "SWEEP" }],
  ["shipyard", { type: "SHIPYARD", action: "INFO" }],
  ["shipyard sell", { type: "SHIPYARD", action: "SELL" }],
  ["shipyard buy trader", { type: "SHIPYARD", action: "BUY", name: "TRADER" }],
  ["shipyard upgrade turns", { type: "SHIPYARD", action: "UPGRADE", name: "TURNS" }],
  ["intel", { type: "INTEL", action: "LIST" }],
];
for (const type of ["SCAN", "RANKINGS", "SEASON", "HELP", "EVENTS", "ROUTE", "MARKET"]) {
  examples.push([type, { type }]);
}
for (const type of ["ROUTE", "MARKET"]) examples.push([type + " ore", { type, commodity: "ORE" }]);
for (const action of ["LOAD", "UNLOAD"]) examples.push([`PLANET ${action} organics 4`, { type: "PLANET", action, commodity: "ORGANICS", quantity: 4 }]);
for (const action of ["DEPOSIT", "WITHDRAW"]) examples.push([`CORP ${action} 9`, { type: "CORP", action, quantity: 9 }]);
for (const action of ["JOIN", "CREATE", "APPLY", "CANCEL", "INVITE", "REVOKE", "ACCEPT", "REJECT", "KICK"]) {
  examples.push([`CORP ${action} Night Watch`, { type: "CORP", action, name: "Night Watch" }]);
}
for (const action of ["INFO", "ROSTER", "PENDING", "INVITES", "LEAVE"]) examples.push([`CORP ${action}`, { type: "CORP", action }]);
for (const action of ["SHARE", "REVOKE"]) examples.push([`INTEL ${action} 12`, { type: "INTEL", action, to: 12 }]);
for (const [input, command] of examples) {
  test(`terminal command ${input}`, () => {
    assert.deepEqual(structuredClone(fixture().parseCommandLine(input, 7)), command);
  });
}
test("rejects malformed commands before sending", () => {
  const { parseCommandLine } = fixture();
  for (const line of ["MOVE -1", "MOVE 2.1", "TRADE BUY ORE 0", "CORP WITHDRAW 1e2", "INTEL SHARE", "TRADE BUY INVALID 3", "PLANET TRANSFER Test", "PLANET TRANSFER Test CONFIRM", "SHIPYARD BUY", "CORP ROLE a", ""]) {
    assert.throws(() => parseCommandLine(line), line);
  }
});
test("preview decisions, request identity and session migration", async () => {
  const { setToken, getToken, request, calls, db, requestId, needsPreview, parseCommandLine } = fixture();
  assert.equal(needsPreview(parseCommandLine("ROUTE")), false);
  assert.equal(needsPreview(parseCommandLine("CORP DEPOSIT 4")), true);
  assert.equal(needsPreview(parseCommandLine("PLANET TRANSFER Test CONFIRM", 3)), true);
  assert.notEqual(requestId(), requestId());
  db.set("token", "old");
  assert.equal(getToken(), "old");
  assert.equal(db.has("token"), false);
  assert.equal(db.get("sovereign_token"), "old");
  setToken("replacement");
  const result = await request("/api/state");
  assert.equal(calls[0].options.headers.get("Authorization"), "Bearer replacement");
  assert.equal(calls[0].options.redirect, "error");
  assert.equal(calls[0].options.mode, "same-origin");
  assert.equal(result.logs[0].msg, "New log");
  assert.equal(result.logs[1].msg, "Legacy log");
  assert.equal(result.sector.event.name, "Solar flare");
  assert.match(result.sector.event.effect, /Resupply\nCommodity: ORE\nPrice effect: 70%/);
  await assert.rejects(request("https://outside.example/api/state"));
  assert.equal(calls.length, 1);
  setToken("");
  assert.equal(getToken(), "");
});
