(() => {
  "use strict";

  function quantity(value) {
    const n = Number(value);
    if (!/^\d+$/.test(value) || !Number.isSafeInteger(n) || n < 1) {
      throw new Error("Use a positive whole number.");
    }
    return n;
  }

  function parseCommandLine(line, sectorID) {
    const [verb, sub, ...args] = line.trim().split(/\s+/);
    const type = verb.toUpperCase();
    const action = sub?.toUpperCase();
    const name = args.join(" ");
    const item = args[0]?.toUpperCase();
    const commodity = value => {
      if (!["ORE", "ORGANICS", "EQUIPMENT"].includes(value)) {
        throw new Error("Choose ore, organics or equipment.");
      }
      return value;
    };
    switch (type) {
      case "SCAN": case "SEASON": case "EVENTS": case "RANKINGS": case "HELP":
        if (!sub) return { type };
        break;
      case "MOVE":
        if (!args.length) return { type, to: quantity(sub) };
        break;
      case "ROUTE": case "MARKET":
        if (!args.length) return sub ? { type, commodity: commodity(action) } : { type };
        break;
      case "TRADE":
        if (["BUY", "SELL"].includes(action) && args.length === 2) {
          return { type, action, commodity: commodity(item), quantity: quantity(args[1]) };
        }
        break;
      case "PLANET":
        if ((!action || action === "INFO") && !args.length) return { type, action: "INFO" };
        if (action === "COLONIZE") return { type, action, name };
        if (["LOAD", "UNLOAD"].includes(action) && args.length === 2) {
          return { type, action, commodity: commodity(item), quantity: quantity(args[1]) };
        }
        if ((action === "UPGRADE" && name.toUpperCase() === "CITADEL") ||
            (action === "UPGRADE_CITADEL" && !name)) return { type, action: "UPGRADE_CITADEL" };
        if (action === "TRANSFER") {
          if (args.length < 2 || args.at(-1).toUpperCase() !== "CONFIRM") {
            throw new Error("Use PLANET TRANSFER <corporation name> CONFIRM to review the transfer.");
          }
          return { type, action, name: args.slice(0, -1).join(" "), text: "CONFIRM", to: quantity(sectorID) };
        }
        break;
      case "CORP":
        if ((!action || ["INFO", "ROSTER", "PENDING", "INVITES", "LEAVE"].includes(action)) && !name) {
          return { type, action: action || "INFO" };
        }
        if (["ROSTER", "PENDING", "INVITES"].includes(action) && args.length === 1) {
          return { type, action, quantity: quantity(item) };
        }
        if (["CREATE", "JOIN", "APPLY", "CANCEL", "INVITE", "ACCEPT", "REJECT", "REVOKE", "KICK", "POLICY"].includes(action) && name) {
          return { type, action, name: action === "POLICY" ? name.toUpperCase() : name };
        }
        if (action === "SAY" && name) return { type, action, text: name };
        if (action === "ROLE" && args.length >= 2) {
          return { type, action, name: args.slice(0, -1).join(" "), text: args.at(-1).toUpperCase() };
        }
        if (["DEPOSIT", "WITHDRAW"].includes(action) && args.length === 1) {
          return { type, action, quantity: quantity(item) };
        }
        break;
      case "INTEL":
        if ((!action || action === "LIST") && !name) return { type, action: "LIST" };
        if (["SHARE", "REVOKE"].includes(action) && args.length === 1) {
          return { type, action, to: quantity(item) };
        }
        break;
      case "MINE":
        if ((!action || action === "INFO") && !name) return { type, action: "INFO" };
        if (action === "DEPLOY" && args.length === 1) return { type, action, quantity: quantity(item) };
        if (action === "SWEEP" && !name) return { type, action };
        break;
      case "SHIPYARD":
        if ((!action || ["INFO", "SELL"].includes(action)) && !name) return { type, action: action || "INFO" };
        if (["BUY", "UPGRADE"].includes(action) && args.length === 1) return { type, action, name: item };
        break;
    }
    throw new Error("Unknown command or missing arguments. Open Help for examples.");
  }

  function needsPreview({ type, action }) {
    if (["MOVE", "TRADE"].includes(type)) return true;
    if (["PLANET", "SHIPYARD", "MINE"].includes(type)) return action !== "INFO";
    if (type === "CORP") return !["INFO", "ROSTER", "INVITES", "PENDING", "SAY"].includes(action);
    return false;
  }

  function requestId() {
    if (crypto.randomUUID) return crypto.randomUUID();
    return Array.from(crypto.getRandomValues(new Uint8Array(16)), n => n.toString(16).padStart(2, "0")).join("");
  }

  window.SCCommands = Object.freeze({ parseCommandLine, needsPreview, requestId });
})();
