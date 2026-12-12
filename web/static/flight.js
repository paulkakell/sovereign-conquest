(() => {
  "use strict";
  const $ = id => document.getElementById(id);
  const value = id => $(id).value.trim();
  const option = (text, val) => new Option(text, val);
  const goods = ["Ore", "Organics", "Equipment"];
  // A port's BUY quantity is its current inventory. Only the remaining
  // capacity can be sold to it. Use the same figures in Port and Trade.
  function portQuote(port, key) {
    const mode = port[key + "_mode"];
    const qty = port[key + "_qty"];
    const price = port[key + "_price"];
    const capacity = port[key + "_base_qty"];
    if (!["BUY", "SELL"].includes(mode) || !Number.isInteger(qty) || !Number.isInteger(price) ||
        (mode === "BUY" && !Number.isInteger(capacity))) return null;
    const buys = mode === "BUY";
    const available = buys ? Math.max(0, capacity - qty) : qty;
    return {
      mode, price, buys, available,
      action: buys ? "Sell to port" : "Buy from port",
      stock: buys ? `${qty} on hand · ${available} wanted` : `${qty} in stock`,
    };
  }
  const button = (text, action) => {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "ghost";
    b.textContent = text;
    b.addEventListener("click", action);
    return b;
  };
  const field = (id, on) => {
    const input = $(id);
    input.closest("label").hidden = !on;
    input.disabled = !on;
  };

  window.createFlightControls = ({ apiFetch, submit }) => {
    let pilot, sector;
    let mapEpoch = 0;
    const known = new Map();
    const panelButtons = Array.from($("toolNav").querySelectorAll("button"));
    const run = command => submit(command, $("actionStatus"));
    const terminal = line => run(window.SCCommands.parseCommandLine(line, sector.id));
    const move = id => run({ type: "MOVE", to: id });
    const form = (id, command) => $(id).addEventListener("submit", event => {
      event.preventDefault();
      try {
        const payload = command();
        if (typeof payload === "string") terminal(payload);
        else run(payload);
      } catch (error) {
        $("actionStatus").textContent = error.message;
      }
    });

    function choosePanel(panel) {
      for (const b of panelButtons) {
        const active = b.dataset.panel === panel;
        b.setAttribute("aria-pressed", String(active));
        $(b.dataset.panel).hidden = !active;
      }
      $("actionStatus").textContent = "";
      if (panel === "mapPanel") refreshMap();
    }
    for (const b of panelButtons) b.addEventListener("click", () => choosePanel(b.dataset.panel));
    for (const b of document.querySelectorAll("[data-command]")) {
      b.addEventListener("click", () => terminal(b.dataset.command));
    }
    for (const select of document.querySelectorAll(".commodities")) {
      for (const item of goods) select.append(option(item, item.toUpperCase()));
    }

    // The guide only navigates the existing controls. Stepping through it
    // never submits commands, fills in fields or assumes a trade succeeded.
    const guide = $("tradeGuide");
    const steps = Array.from(guide.querySelectorAll("[data-guide-panel]"));
    let step = 0;
    let guideTab;
    function showStep(index) {
      step = index;
      steps.forEach((lesson, i) => { lesson.hidden = i !== step; });
      const panel = steps[step].dataset.guidePanel;
      guideTab = panelButtons.find(b => b.dataset.panel === panel);
      $("guideProgress").textContent = `Step ${step + 1} of ${steps.length}`;
      $("guideBack").disabled = step === 0;
      $("guideNext").textContent = step === steps.length - 1 ? "Finish" : "Next";
      $("guideOpen").textContent = "Open " + guideTab.textContent;
      $("guideOpen").setAttribute("aria-controls", panel);
    }
    $("guideOpen").addEventListener("click", () => {
      const panel = guideTab.dataset.panel;
      if ($(panel).hidden) choosePanel(panel);
      guideTab.focus();
    });
    $("guideBack").addEventListener("click", () => {
      showStep(step - 1);
      if (step === 0) $("guideNext").focus();
    });
    $("guideNext").addEventListener("click", () => {
      if (step + 1 < steps.length) return showStep(step + 1);
      guide.open = false;
      guide.querySelector("summary").focus();
      showStep(0);
    });

    function guideHint() {
      if (!pilot.is_admin && pilot.turns === 0) {
        return "Out of turns. Plan in Intel while you wait, then select Refresh. By default, one turn returns every two minutes.";
      }
      const full = pilot.cargo_ore + pilot.cargo_organics + pilot.cargo_equipment >= pilot.cargo_max;
      if (full) return "Cargo full. The route planner needs room for a new purchase. Follow your saved path or check Market for a buyer.";
      if (!sector.port) return "No port here. Pick another warp in Travel. A scan here records local hazards.";
      const buyers = goods.filter(item => {
        const quote = portQuote(sector.port, item.toLowerCase());
        return quote?.buys && quote.available > 0;
      });
      return buyers.length ? "This port is buying " + buyers.join(", ").toLowerCase() + ". Check Trade for demand."
        : "No current bids here. Check Intel for buyers or scout another port.";
    }

    function renderPort(port) {
      if (!port) {
        $("portDetails").textContent = "No port in this sector.";
        return;
      }
      const lines = goods.map(item => {
        const q = portQuote(port, item.toLowerCase());
        return q ? `${item}: ${q.mode} · ${q.action}\n  Price=${q.price} per unit · Qty=${q.stock}` : `${item}: Quote unavailable`;
      });
      if (port.name) lines.unshift(port.name);
      $("portDetails").textContent = lines.join("\n");
    }

    function portHint() {
      const key = value("tradeItem").toLowerCase();
      const port = sector?.port;
      if (!port) {
        $("marketHint").textContent = "No port here. Look up routes from your scans.";
        return;
      }
      const q = portQuote(port, key);
      $("marketHint").textContent = q
        ? `${q.action} · ${key} at ${q.price} credits per unit · ${q.available} units ${q.buys ? "wanted" : "in stock"}. Preview for a current quote.`
        : "Quote unavailable. Refresh to check this port.";
    }

    function planetFields() {
      const key = value("planetAction");
      field("planetName", key === "COLONIZE");
      field("transferName", key === "TRANSFER");
      for (const id of ["planetItem", "planetQty"]) field(id, ["LOAD", "UNLOAD"].includes(key));
      $("planetSubmit").textContent = key === "INFO" ? "Inspect" : "Preview change";
      $("transferWarning").hidden = key !== "TRANSFER";
      $("transferWarning").textContent = pilot?.corp_name
        ? `You will give ${pilot.corp_name} ownership of the planet and all stored cargo. You will lose personal control.`
        : "Join a corporation before transferring your planet.";
    }
    function shipFields() {
      field("shipName", value("shipAction") === "BUY");
      field("shipUpgrade", value("shipAction") === "UPGRADE");
    }
    function corpFields() {
      const key = value("corpAction");
      const money = ["DEPOSIT", "WITHDRAW"].includes(key);
      const corp = ["CREATE", "JOIN", "APPLY", "CANCEL"].includes(key);
      field("corpArg", !["POLICY", "LEAVE"].includes(key));
      field("corpRole", key === "ROLE");
      field("corpPolicy", key === "POLICY");
      $("corpLabel").textContent = key === "SAY" ? "Message" : money ? "Credits" : corp ? "Corporation" : "Username";
      $("corpArg").inputMode = money ? "numeric" : "text";
      $("corpArg").value = "";
      $("corpSubmit").textContent = key === "SAY" ? "Send message" : "Preview change";
    }
    $("planetAction").addEventListener("change", planetFields);
    $("shipAction").addEventListener("change", shipFields);
    $("corpAction").addEventListener("change", corpFields);
    $("tradeItem").addEventListener("change", portHint);
    $("scanBtn").addEventListener("click", () => terminal("SCAN"));
    $("routeBtn").addEventListener("click", () => terminal("ROUTE " + value("tradeItem")));
    form("tradeForm", () => `TRADE ${value("tradeAction")} ${value("tradeItem")} ${value("tradeQty")}`);
    form("planetForm", () => {
      const action = value("planetAction");
      const cmd = { type: "PLANET", action };
      if (action === "TRANSFER") {
        if (!sector.planet || !pilot.corp_name || value("transferName") !== pilot.corp_name) {
          throw new Error("A transfer requires a planet here and your exact corporation name.");
        }
        return { ...cmd, name: pilot.corp_name, text: "CONFIRM", to: sector.id };
      }
      if (action === "COLONIZE") return { ...cmd, name: value("planetName") };
      if (["LOAD", "UNLOAD"].includes(action)) return `PLANET ${action} ${value("planetItem")} ${value("planetQty")}`;
      return cmd;
    });
    form("shipForm", () => {
      const action = value("shipAction");
      return { type: "SHIPYARD", action, ...(action === "SELL" ? {} : { name: value(action === "BUY" ? "shipName" : "shipUpgrade") }) };
    });
    form("corpForm", () => {
      const action = value("corpAction");
      const cmd = { type: "CORP", action };
      const arg = value("corpArg");
      if (action === "LEAVE") return cmd;
      if (action === "POLICY") return { ...cmd, name: value("corpPolicy") };
      if (!arg) throw new Error("Enter a value for the selected action.");
      if (action === "SAY") return { ...cmd, text: arg };
      if (action === "ROLE") return { ...cmd, name: arg, text: value("corpRole") };
      if (["DEPOSIT", "WITHDRAW"].includes(action)) return `CORP ${action} ${arg}`;
      return { ...cmd, name: arg };
    });
    form("intelForm", () => `INTEL ${value("intelAction")} ${value("intelSector")}`);

    // Draw a navigable, directed neighborhood of the selected discovered node.
    // Destinations outside the pilot's own map never get labels or controls.
    function draw(id) {
      const focus = known.get(id);
      if (!focus) return;
      $("mapFocus").value = id;
      const chart = $("starChart");
      const destinations = (focus.warps || []).filter(to => known.has(to) && to !== id);
      chart.replaceChildren();
      const all = [id, ...destinations];
      const rings = Math.ceil(destinations.length / 8) || 1;
      for (const [i, target] of all.entries()) {
        const node = known.get(target);
        const pin = button("#" + target, () => draw(target));
        pin.setAttribute("aria-label", `Center on ${node.name}, sector ${target}`);
        pin.title = node.name;
        if (sector.id === target) pin.classList.add("here");
        if (node.is_protectorate) pin.classList.add("protected");
        if (i) {
          const ring = Math.ceil(i / 8);
          const count = Math.min(8, destinations.length - (ring - 1) * 8);
          const angle = (i - 1) % 8 / count * Math.PI * 2 - Math.PI / 2;
          const radius = 37 * ring / rings;
          pin.style.left = `${50 + radius * Math.cos(angle)}%`;
          pin.style.top = `${50 + radius * Math.sin(angle)}%`;
          const ray = document.createElement("span");
          ray.style.transform = `rotate(${angle}rad)`;
          ray.style.width = `${radius}%`;
          chart.append(ray);
        }
        chart.append(pin);
      }
      const features = [focus.is_protectorate && "Protectorate", focus.has_planet && "Planet", focus.has_port && "Port"].filter(Boolean);
      $("mapDetail").textContent = [
        `#${id} ${focus.name}${sector.id === id ? " (you are here)" : ""}`,
        features.join(" · "),
        `Known outbound warps: ${destinations.map(n => "#" + n).join(", ") || "none"}`,
      ].filter(Boolean).join("\n");
      const routes = $("mapTravel");
      routes.replaceChildren();
      const direct = (sector.warps || []).filter(to => known.has(to));
      for (const to of direct) {
        if (id === sector.id || to === id) routes.append(button(`Preview move #${to}`, () => move(to)));
      }
    }

    async function refreshMap() {
      const epoch = ++mapEpoch;
      const nodes = new Map();
      $("mapStatus").textContent = "Loading discoveries…";
      $("mapFocus").replaceChildren();
      $("starChart").replaceChildren();
      $("mapTravel").replaceChildren();
      $("mapDetail").textContent = "";
      known.clear();
      try {
        let after = 0;
        do {
          const page = await apiFetch(after ? `/api/map?after=${after}` : "/api/map");
          if (epoch !== mapEpoch) return;
          if (page.current_sector && page.current_sector !== sector.id) throw new Error("Position changed. Refresh your game state.");
          for (const item of page.sectors || []) nodes.set(item.id, item);
          if (!page.next_after) break;
          if (!Number.isSafeInteger(page.next_after) || page.next_after <= after) throw new Error("Invalid discovery page.");
          after = page.next_after;
        } while (true);
        if (!nodes.has(sector.id)) throw new Error("Refresh your sector to update the map.");
        const fragment = document.createDocumentFragment();
        for (const [id, node] of nodes) {
          known.set(id, node);
          fragment.append(option(`#${id} ${node.name}`, id));
        }
        $("mapFocus").append(fragment);
        $("discCount").textContent = String(nodes.size);
        $("mapStatus").textContent = `${nodes.size} discovered · Filled = current sector · Green = Protectorate`;
        draw(sector.id);
      } catch (error) {
        if (epoch === mapEpoch) $("mapStatus").textContent = error.message;
      }
    }
    $("mapFocus").addEventListener("change", () => draw(Number(value("mapFocus"))));
    $("mapHome").addEventListener("click", () => draw(sector.id));
    $("mapRefresh").addEventListener("click", refreshMap);

    function update(player, view) {
      const moved = view.id !== sector?.id || player.season_id !== pilot?.season_id;
      pilot = player;
      sector = view;
      $("guideHint").textContent = guideHint();
      renderPort(view.port);
      $("shipType").textContent = player.ship_type;
      $("scanBtn").textContent = player.is_admin ? "Scan sector" : "Scan · 1 turn";
      if (moved) {
        $("discCount").textContent = "See My map";
        $("intelSector").value = view.id;
        $("transferName").value = "";
      }
      $("warpOptions").replaceChildren(...(view.warps || []).map(id => button("#" + id, () => move(id))));
      $("cargoSummary").textContent = `On board · Ore ${player.cargo_ore} · Organics ${player.cargo_organics} · Equipment ${player.cargo_equipment}`;
      $("shipSummary").textContent = `${player.ship_type} · ${player.cargo_max} cargo · ${player.turns_max} turns. ${view.has_shipyard ? "Shipyard available." : "Visit a Protectorate shipyard to make changes."}`;
      $("planetSummary").textContent = view.planet ? `${view.planet.name} · ${view.planet.owner || "Unowned"}` : "No planet here.";
      planetFields();
      shipFields();
      portHint();
      if (!$("mapPanel").hidden) refreshMap();
    }

    function reset() {
      ++mapEpoch;
      pilot = sector = null;
      guide.open = false;
      showStep(0);
      known.clear();
      for (const id of ["tradeForm", "planetForm", "corpForm", "shipForm", "intelForm"]) $(id).reset();
      for (const id of ["mapFocus", "starChart", "mapTravel", "mapStatus", "mapDetail", "warpOptions",
        "guideHint", "portDetails", "marketHint"]) $(id).replaceChildren();
      corpFields();
      choosePanel("travelPanel");
    }
    reset();
    return { update, reset };
  };
})();
