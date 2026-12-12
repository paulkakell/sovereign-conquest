(() => {
  "use strict";
  const { getToken, setToken, request } = window.SCClient;
  const { parseCommandLine, needsPreview, requestId } = window.SCCommands;
  const $ = (id) => document.getElementById(id);
  const show = (el, on = true) => {
    if (!el) return;
    el.style.display = on ? "" : "none";
  };

  let token = getToken();
  let session = new AbortController();
  let turnInFlight = false;
  let stateGeneration = 0;
  const review = $("commandReview");
  let currentPlayer = null;
  let currentSector = null;
  let unreadTimer = null;
  let activePage = "game"; // game | messages | adminMap | adminUsers
  let activeMsgTab = "inbox"; // inbox | sent

  // Auth UI
  const auth = $("auth");
  const tabLogin = $("tabLogin");
  const tabRegister = $("tabRegister");
  const loginPanel = $("loginPanel");
  const registerPanel = $("registerPanel");
  const pwChangePanel = $("pwChangePanel");
  const authMsg = $("authMsg");

  // Game UI
  const game = $("game");
  const topbar = $("topbar");
  const pilotName = $("pilotName");
  const rankName = $("rankName");
  const xpValue = $("xpValue");
  const corpName = $("corpName");
  const seasonName = $("seasonName");
  const sectorName = $("sectorName");
  const credits = $("credits");
  const turns = $("turns");
  const cargo = $("cargo");
  const cargoCap = $("cargoCap");

  const messagesNavBtn = $("messagesNavBtn");
  const msgBadge = $("msgBadge");
  const adminMapBtn = $("adminMapBtn");
  const adminUsersBtn = $("adminUsersBtn");
  const userManager = window.createAdminUserManager({ apiFetch, logout, currentUser: () => currentPlayer });
  const refreshBtn = $("refreshBtn");
  const logoutBtn = $("logoutBtn");

  const flight = window.createFlightControls({ apiFetch, submit });
  const corpInfo = $("corpInfo");
  const planetInfo = $("planetInfo");

  const sectorDetails = $("sectorDetails");
  const portDetails = $("portDetails");
  const eventDetails = $("eventDetails");
  const logBox = $("log");

  const commandInput = $("commandInput");
  const sendCmdBtn = $("sendCmdBtn");
  const cmdMsg = $("cmdMsg");
  const helpText = $("helpText");

  // Pages
  const pageGame = $("pageGame");
  const pageMessages = $("pageMessages");
  const pageAdminMap = $("pageAdminMap");

  // Messaging page
  const inboxTabBtn = $("inboxTabBtn");
  const sentTabBtn = $("sentTabBtn");
  const inboxPanel = $("inboxPanel");
  const sentPanel = $("sentPanel");
  const refreshInboxBtn = $("refreshInboxBtn");
  const refreshSentBtn = $("refreshSentBtn");
  const dmInbox = $("dmInbox");
  const dmSent = $("dmSent");

  const sendMsgForm = $("sendMsgForm");
  const msgTo = $("msgTo");
  const msgSubject = $("msgSubject");
  const msgBody = $("msgBody");
  const msgAttachment = $("msgAttachment");
  const relatedMessageId = $("relatedMessageId");
  const replyContext = $("replyContext");
  const replyActions = $("replyActions");
  const cancelReplyBtn = $("cancelReplyBtn");
  const msgSendStatus = $("msgSendStatus");

  // Admin map page
  const refreshAdminMapBtn = $("refreshAdminMapBtn");
  const adminMapPre = $("adminMapPre");
  const adminMapMsg = $("adminMapMsg");

  const ver = $("ver");

  function setAuthTab(which) {
    if (which === "login") {
      tabLogin.classList.add("active");
      tabRegister.classList.remove("active");
      show(loginPanel, true);
      show(registerPanel, false);
    } else {
      tabRegister.classList.add("active");
      tabLogin.classList.remove("active");
      show(registerPanel, true);
      show(loginPanel, false);
    }
    show(pwChangePanel, false);
    authMsg.textContent = "";
  }

  function fmtTime(ts) {
    if (!ts) return "";
    try {
      return new Date(ts).toLocaleString();
    } catch {
      return String(ts);
    }
  }

  async function apiFetch(path, opts = {}) {
    const active = session;
    try {
      const data = await request(path, { ...opts, signal: active.signal }, token);
      active.signal.throwIfAborted();
      return data;
    } catch (error) {
      if (active !== session) throw new Error("Session ended.");
      if (token && error.data?.code === "password_change_required") {
        showPasswordChange();
      } else if (token && (["account_suspended", "account_banned", "session_revoked"].includes(error.data?.code)
        || (error.status === 401 && path !== "/api/change_password"))) {
        logout();
        authMsg.textContent = error.message;
      }
      throw error;
    }
  }

  function showPasswordChange() {
    stopUnreadPolling();
    showAuthUI();
    show(loginPanel, false);
    show(registerPanel, false);
    show(auth.querySelector(".tabs"), false);
    show(pwChangePanel);
    authMsg.textContent = "Change your password before continuing.";
    $("oldPass").focus();
  }

  async function loadVersion() {
    try {
      const data = await apiFetch("/api/version");
      if (data?.version) ver.textContent = data.version;
    } catch {
      // ignore
    }
  }

  function showGameUI() {
    show(auth, false);
    show(game, true);
    show(topbar, true);
  }

  function showAuthUI() {
    show(game, false);
    show(topbar, false);
    show(auth, true);
  }

  function setPage(page) {
    activePage = page;
    show($("flightBtn"), page !== "game");
    show(pageGame, page === "game");
    show(pageMessages, page === "messages");
    show(pageAdminMap, page === "adminMap");
    show($("pageAdminUsers"), page === "adminUsers");
  }

  function updateBadge(unread) {
    const n = Number(unread || 0);
    if (n > 0) {
      msgBadge.textContent = String(n);
      show(msgBadge, true);
    } else {
      show(msgBadge, false);
    }
  }

  async function refreshUnreadCount() {
    if (!token) return;
    try {
      const data = await apiFetch("/api/messages/unread_count");
      updateBadge(data?.unread || 0);
    } catch {
      // ignore
    }
  }

  function startUnreadPolling() {
    stopUnreadPolling();
    refreshUnreadCount();
    unreadTimer = setInterval(refreshUnreadCount, 20000);
  }

  function stopUnreadPolling() {
    if (unreadTimer) {
      clearInterval(unreadTimer);
      unreadTimer = null;
    }
  }

  function renderPlayer(p) {
    currentPlayer = p;
    pilotName.textContent = p.username;

    // Rank display
    const lvl = p.level || 1;
    const rank = p.rank || "";
    rankName.textContent = `L${lvl}${rank ? " • " + rank : ""}`;

    const xp = p.xp || 0;
    const next = p.next_level_xp || 0;
    if (next > 0 && next > xp) {
      xpValue.textContent = `${xp}/${next}`;
    } else {
      xpValue.textContent = String(xp);
    }

    corpName.textContent = p.corp_name || "-";
    seasonName.textContent = p.season_name || "-";
    credits.textContent = String(p.credits ?? 0);
    turns.textContent = `${p.turns ?? 0}/${p.turns_max ?? 0}`;
    cargo.textContent = `${(p.cargo_ore ?? 0) + (p.cargo_organics ?? 0) + (p.cargo_equipment ?? 0)}`;
    cargoCap.textContent = String(p.cargo_max ?? 0);

    corpInfo.textContent = p.corp_name ? `${p.corp_name} (${p.corp_role || ""})` : "-";

    // Admin-only UI
    if (p.is_admin) {
      show(adminMapBtn, true);
      show(adminUsersBtn, true);
    } else {
      show(adminMapBtn, false);
      show(adminUsersBtn, false);
    }
  }

  function renderSector(s) {
    currentSector = s;
    sectorName.textContent = s?.name ? `${s.name} (#${s.id})` : `#${s?.id ?? "?"}`;

    const lines = [];
    lines.push(`Sector: ${s.id} ${s.name}`);
    if (s.is_protectorate) {
      lines.push(`Protectorate space: ${s.protectorate_fighters ?? 0} fighters on patrol.`);
      lines.push(`Shipyard: ${s.has_shipyard ? "available" : "-"}`);
    }
    lines.push(`Warps: ${(s.warps || []).join(", ") || "(none)"}`);
    lines.push(`Mines: ${s.mines ?? 0}`);

    if (s.planet) {
      const owner = s.planet.owner || "(unowned)";
      lines.push(`Planet: ${s.planet.name} | Owner: ${owner} | Citadel: ${s.planet.citadel_level ?? 0}`);
      planetInfo.textContent = `${s.planet.name} (${owner})`;
    } else {
      lines.push("Planet: (none)");
      planetInfo.textContent = "-";
    }

    sectorDetails.textContent = lines.join("\n");

    // Port
    renderPort(s.port);

    // Event
    renderEvent(s.event);
    flight.update(currentPlayer, s);
  }

  function renderPort(p) {
    if (!p) {
      portDetails.textContent = "No port in this sector.";
      return;
    }

    const lines = [];
    lines.push(`Port: ${p.name || "(spaceport)"}`);
    lines.push(`Ore: ${p.ore_mode} Qty=${p.ore_qty} Price=${p.ore_price}`);
    lines.push(`Organics: ${p.organics_mode} Qty=${p.organics_qty} Price=${p.organics_price}`);
    lines.push(`Equipment: ${p.equipment_mode} Qty=${p.equipment_qty} Price=${p.equipment_price}`);
    portDetails.textContent = lines.join("\n");
  }

  function renderEvent(e) {
    if (!e) {
      eventDetails.textContent = "No active event.";
      return;
    }
    const lines = [];
    lines.push(`Event: ${e.name}`);
    lines.push(`Effect: ${e.effect}`);
    lines.push(`Ends: ${fmtTime(e.ends_at)}`);
    eventDetails.textContent = lines.join("\n");
  }

  function renderLogs(logs) {
    // Both state and commands return the entire recent history, newest first.
    // Replacing it prevents duplicates without retaining unbounded history.
    const entries = document.createDocumentFragment();
    for (const entry of logs || []) {
      const div = document.createElement("div");
      div.className = "logline";
      div.textContent = `[${entry.kind}] ${entry.msg}`;
      entries.append(div);
    }
    logBox.replaceChildren(entries);
  }

  function render(data) {
    if (data.state?.must_change_password) {
      showPasswordChange();
      return false;
    }
    if (data.state) renderPlayer(data.state);
    if (data.sector) renderSector(data.sector);
    renderLogs(data.logs);
    return true;
  }

  async function refreshState() {
    const generation = ++stateGeneration;
    const data = await apiFetch("/api/state");
    if (generation !== stateGeneration) return false;
    return render(data);
  }

  async function refreshHelp() {
    try {
      const data = await apiFetch("/api/help");
      if (data?.help) {
        helpText.textContent = data.help.join("\n");
      }
    } catch {
      // ignore
    }
  }

  function confirmOrder(title, message, cost, risk, label) {
    $("reviewHeading").textContent = title;
    $("reviewSummary").textContent = message;
    $("reviewCost").textContent = cost;
    $("reviewRisk").textContent = risk;
    $("confirmCommand").textContent = label;
    review.returnValue = "cancel";
    review.showModal();
    return new Promise(resolve => {
      review.addEventListener("close", () => resolve(review.returnValue === "submit"), { once: true });
    });
  }

  $("confirmCommand").addEventListener("click", () => review.close("submit"));
  $("cancelCommand").addEventListener("click", () => review.close("cancel"));

  async function submit(command, status = cmdMsg) {
    if (turnInFlight || !currentPlayer) return;
    const active = session;
    turnInFlight = true;
    refreshBtn.disabled = true;
    sendCmdBtn.disabled = true;
    status.classList.remove("bad");
    status.textContent = "Checking command…";
    const order = { ...command, season_id: currentPlayer.season_id, request_id: requestId() };
    try {
      if (needsPreview(order)) {
        const quote = await apiFetch("/api/preview", { method: "POST", json: order });
        if (!quote.ok || !quote.quote) {
          status.classList.add("bad");
          status.textContent = quote.message || "Preview unavailable. Refresh and try again.";
          return;
        }
        order.quote = quote.quote;
        const transfer = order.type === "PLANET" && order.action === "TRANSFER";
        const cost = `Turns used: ${quote.turns} · Credits: ${quote.credits > 0 ? "+" : ""}${quote.credits}`;
        const risk = transfer ? "You will lose personal control of the planet and its stored cargo." : quote.risk;
        const confirmed = await confirmOrder("Review command", quote.message, cost, risk || "", transfer ? "Transfer ownership" : "Confirm");
        if (session !== active) return;
        if (!confirmed) {
          status.textContent = "Cancelled. No action taken.";
          return;
        }
      }
      // Retry the same body only on an uncertain response, always with the
      // original actor, season, quote and receipt ID. Never replay a rejection.
      let response;
      let retried = false;
      while (session === active) {
        try {
          response = await apiFetch("/api/command", { method: "POST", json: order });
          break;
        } catch (error) {
          if (session !== active || (error.status && error.status < 500)) throw error;
          const retry = await confirmOrder("Response interrupted", "The server may have completed this action.",
            "Retry uses the same command receipt.", "If you cancel, refresh your state before placing another order.", "Retry");
          if (!retry) {
            status.textContent = "Result unknown. Refresh to verify your state.";
            return;
          }
          retried = true;
        }
      }
      if (session !== active) return;
      ++stateGeneration;
      if (retried) await refreshState();
      else if (response.state) render(response);
      status.classList.toggle("bad", !response.ok);
      status.textContent = response.message || response.error || "Command completed.";
      if (response.ok && order.type === "CORP" && order.action === "SAY") $("corpArg").value = "";
      if (response.ok && order.type === "PLANET" && order.action === "TRANSFER") $("transferName").value = "";
      refreshUnreadCount();
    } catch (error) {
      if (session !== active) return;
      status.classList.add("bad");
      status.textContent = error.message || "Command failed.";
      if (error.status === 409) {
        try { await refreshState(); }
        catch { status.textContent += " Refresh your state before trying again."; }
      }
    } finally {
      if (session === active) {
        refreshBtn.disabled = false;
        sendCmdBtn.disabled = false;
        turnInFlight = false;
      }
    }
  }

  function sendCommand() {
    try {
      const cmd = parseCommandLine(commandInput.value, currentSector?.id);
      return submit(cmd);
    } catch (error) {
      cmdMsg.classList.add("bad");
      cmdMsg.textContent = error.message;
    }
  }

  function setMsgTab(tab) {
    activeMsgTab = tab;
    if (tab === "inbox") {
      inboxTabBtn.classList.add("active");
      sentTabBtn.classList.remove("active");
      show(inboxPanel, true);
      show(sentPanel, false);
    } else {
      sentTabBtn.classList.add("active");
      inboxTabBtn.classList.remove("active");
      show(sentPanel, true);
      show(inboxPanel, false);
    }
  }

  async function refreshInbox() {
    dmInbox.textContent = "";
    try {
      const data = await apiFetch("/api/messages/inbox");
      const msgs = data?.messages || [];
      renderMessageList(dmInbox, msgs, "inbox");

      // Mark unread as read.
      const unread = msgs.filter((m) => !m.read_at).map((m) => m.id);
      if (unread.length > 0) {
        await apiFetch("/api/messages/mark_read", { method: "POST", json: { message_ids: unread } });
        refreshUnreadCount();
      }
    } catch (e) {
      dmInbox.textContent = e.message || "Failed to load inbox";
    }
  }

  async function refreshSent() {
    dmSent.textContent = "";
    try {
      const data = await apiFetch("/api/messages/sent");
      const msgs = data?.messages || [];
      renderMessageList(dmSent, msgs, "sent");
    } catch (e) {
      dmSent.textContent = e.message || "Failed to load sent";
    }
  }

  function setReplyContext(msg) {
    if (!msg) {
      relatedMessageId.value = "";
      replyContext.textContent = "";
      show(replyContext, false);
      show(replyActions, false);
      return;
    }

    relatedMessageId.value = String(msg.id);
    replyContext.textContent = `Replying to message #${msg.id} from ${msg.from}`;
    show(replyContext, true);
    show(replyActions, true);
  }

  function quoteBody(msg) {
    const header = `On ${fmtTime(msg.created_at)}, ${msg.from} wrote:`;
    const quoted = (msg.body || "")
      .split("\n")
      .map((l) => "> " + l)
      .join("\n");
    return `\n\n${header}\n${quoted}`;
  }

  function renderMessageList(container, messages, mode) {
    if (!messages || messages.length === 0) {
      container.textContent = "(no messages)";
      return;
    }

    container.replaceChildren();
    for (const m of messages) {
      const item = document.createElement("div");
      item.className = "msgitem" + (!m.read_at && mode === "inbox" ? " unread" : "");

      const meta = document.createElement("div");
      meta.className = "msgmeta";
      const subject = document.createElement("strong");
      subject.textContent = m.subject || "(no subject)";
      meta.append(subject);
      for (const text of [m.kind, `${m.from} → ${m.to}`, fmtTime(m.created_at), m.read_at ? "Read" : mode === "inbox" ? "Unread" : ""]) {
        if (!text) continue;
        const detail = document.createElement("span");
        detail.className = "small";
        detail.textContent = text;
        meta.append(detail);
      }

      const body = document.createElement("div");
      body.className = "pre";
      body.textContent = m.body || "";

      const att = document.createElement("div");
      for (const file of m.attachments || []) {
        if (!Number.isSafeInteger(file.id) || file.id < 1) continue;
        const download = document.createElement("button");
        download.className = "ghost";
        download.textContent = file.filename || "Attachment";
        download.addEventListener("click", async () => {
          try {
            const blob = await apiFetch(`/api/messages/attachments/${file.id}`, { download: true });
            const link = document.createElement("a");
            link.href = URL.createObjectURL(blob);
            link.download = download.textContent;
            document.body.append(link);
            link.click();
            link.remove();
            setTimeout(() => URL.revokeObjectURL(link.href), 1000);
          } catch (error) {
            alert(error.message);
          }
        });
        att.append(download);
      }

      const actions = document.createElement("div");
      actions.className = "msgactions";

      const replyBtn = document.createElement("button");
      replyBtn.className = "ghost";
      replyBtn.textContent = "Reply";
      replyBtn.addEventListener("click", () => {
        setMsgTab("inbox");
        setReplyContext(m);
        msgTo.value = m.from || "";
        const subj = m.subject || "";
        msgSubject.value = subj.toLowerCase().startsWith("re:") ? subj : (subj ? `Re: ${subj}` : "Re:");
        msgBody.value = (msgBody.value || "") + quoteBody(m);
        msgBody.focus();
      });

      const delBtn = document.createElement("button");
      delBtn.className = "ghost";
      delBtn.textContent = "Delete";
      delBtn.addEventListener("click", async () => {
        if (!confirm("Delete this message?")) return;
        try {
          await apiFetch("/api/messages/delete", { method: "POST", json: { message_id: m.id } });
          if (mode === "inbox") await refreshInbox();
          else await refreshSent();
          refreshUnreadCount();
        } catch (e) {
          alert(e.message || "Delete failed");
        }
      });

      const reportBtn = document.createElement("button");
      reportBtn.className = "ghost";
      reportBtn.textContent = "Report";
      reportBtn.addEventListener("click", async () => {
        if (!confirm("Report this message as abusive/spam?")) return;
        try {
          await apiFetch("/api/messages/report", { method: "POST", json: { message_id: m.id } });
          alert("Reported.");
        } catch (e) {
          alert(e.message || "Report failed");
        }
      });

      // Only allow reply from inbox; for sent we allow delete.
      if (mode === "inbox") actions.appendChild(replyBtn);
      actions.appendChild(delBtn);
      if (mode === "inbox") actions.appendChild(reportBtn);

      item.appendChild(meta);
      item.appendChild(body);
      if (att.childElementCount) item.appendChild(att);
      item.appendChild(actions);

      container.appendChild(item);
    }
  }

  async function sendMessage(e) {
    e.preventDefault();
    msgSendStatus.textContent = "";

    const to = (msgTo.value || "").trim();
    const subject = (msgSubject.value || "").trim();
    const body = (msgBody.value || "").trim();
    const rel = (relatedMessageId.value || "").trim();

    if (!to || !body) {
      msgSendStatus.textContent = "To and Body are required.";
      return;
    }

    try {
      const file = msgAttachment?.files?.[0];
      if (file) {
        const fd = new FormData();
        fd.append("to_username", to);
        fd.append("subject", subject);
        fd.append("body", body);
        if (rel) fd.append("related_message_id", rel);
        fd.append("attachment", file, file.name);
        await apiFetch("/api/messages/send", { method: "POST", body: fd });
      } else {
        const payload = { to_username: to, subject, body };
        if (rel) payload.related_message_id = Number(rel);
        await apiFetch("/api/messages/send", { method: "POST", json: payload });
      }

      msgSendStatus.textContent = "Sent.";
      msgBody.value = "";
      msgAttachment.value = "";
      setReplyContext(null);

      // Refresh lists
      await refreshSent();
      await refreshUnreadCount();
    } catch (e2) {
      msgSendStatus.textContent = e2.message || "Send failed";
    }
  }

  async function refreshAdminMap() {
    adminMapMsg.textContent = "";
    adminMapPre.textContent = "";
    try {
      const data = await apiFetch("/api/admin/ansi_map");
      adminMapPre.textContent = data?.map || "(empty)";
    } catch (e) {
      adminMapMsg.textContent = e.message || "Failed to load map";
    }
  }

  async function authenticate(path, username, password) {
    authMsg.textContent = "";
    const data = await apiFetch(path, { method: "POST", json: { username, password } });
    if (!data?.token) throw new Error("Login failed. Please try again.");
    setToken(data.token);
    token = data.token;
    $("loginPass").value = "";
    $("regPass").value = "";
    await enterGame(data);
  }

  async function enterGame(data) {
    const ready = data?.state && data.sector ? render(data) : await refreshState();
    if (!ready) return;
    setPage("game");
    showGameUI();
    startUnreadPolling();
    await refreshHelp();
  }

  function logout(clearStorage = true) {
    session.abort();
    session = new AbortController();
    if (review.open) review.close("cancel");
    ++stateGeneration;
    turnInFlight = false;
    refreshBtn.disabled = sendCmdBtn.disabled = false;
    token = "";
    if (clearStorage) setToken("");
    stopUnreadPolling();
    showAuthUI();
    show(auth.querySelector(".tabs"));
    setAuthTab("login");
    currentPlayer = currentSector = null;
    userManager.clear();
    flight.reset();
    $("pwChangeForm").reset();
    sendMsgForm.reset();
    setReplyContext(null);
    commandInput.value = "";
    for (const el of [dmInbox, dmSent, logBox, adminMapPre, cmdMsg, msgSendStatus]) el.replaceChildren();
    updateBadge(0);
    show(adminUsersBtn, false);
    show(adminMapBtn, false);
  }

  window.addEventListener("storage", event => {
    if ((event.key === "sovereign_token" || event.key === null) && token && getToken() !== token) logout(false);
  });
  $("flightBtn").addEventListener("click", () => setPage("game"));
  $("cancelPassword").addEventListener("click", () => logout());

  // Event wiring
  tabLogin.addEventListener("click", () => setAuthTab("login"));
  tabRegister.addEventListener("click", () => setAuthTab("register"));

  $("loginForm").addEventListener("submit", async (e) => {
    e.preventDefault();
    try {
      await authenticate("/api/login", $("loginUser").value, $("loginPass").value);
    } catch (err) {
      authMsg.textContent = err.message || "Login failed";
    }
  });

  $("registerForm").addEventListener("submit", async (e) => {
    e.preventDefault();
    try {
      await authenticate("/api/register", $("regUser").value, $("regPass").value);
    } catch (err) {
      authMsg.textContent = err.message || "Register failed";
    }
  });

  $("pwChangeForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    try {
      const data = await apiFetch("/api/change_password", {
        method: "POST",
        json: { old_password: $("oldPass").value, new_password: $("newPass").value },
      });
      if (!data.token) {
        logout();
        authMsg.textContent = "Password updated. Sign in again.";
        return;
      }
      setToken(data.token);
      token = data.token;
      $("pwChangeForm").reset();
      await enterGame();
    } catch (err) {
      authMsg.textContent = err.message || "Password change failed";
    }
  });

  refreshBtn.addEventListener("click", async () => {
    try {
      await refreshState();
      refreshUnreadCount();
    } catch (e) {
      if (token) cmdMsg.textContent = e.message;
    }
  });

  logoutBtn.addEventListener("click", () => logout());

  sendCmdBtn.addEventListener("click", sendCommand);
  commandInput.addEventListener("keydown", (e) => {
    if (e.key === "Enter") {
      e.preventDefault();
      sendCommand();
    }
  });

  messagesNavBtn.addEventListener("click", async () => {
    if (activePage !== "messages") {
      setPage("messages");
      setMsgTab("inbox");
      await refreshInbox();
      await refreshSent();
    } else {
      setPage("game");
    }
  });

  adminMapBtn.addEventListener("click", async () => {
    if (activePage !== "adminMap") {
      setPage("adminMap");
      await refreshAdminMap();
    } else {
      setPage("game");
    }
  });

  adminUsersBtn.addEventListener("click", async () => {
    if (activePage === "adminUsers") { setPage("game"); return; }
    setPage("adminUsers");
    await userManager.load();
  });

  inboxTabBtn.addEventListener("click", async () => {
    setMsgTab("inbox");
    await refreshInbox();
  });
  sentTabBtn.addEventListener("click", async () => {
    setMsgTab("sent");
    await refreshSent();
  });
  refreshInboxBtn.addEventListener("click", refreshInbox);
  refreshSentBtn.addEventListener("click", refreshSent);

  cancelReplyBtn.addEventListener("click", () => setReplyContext(null));

  sendMsgForm.addEventListener("submit", sendMessage);

  refreshAdminMapBtn.addEventListener("click", refreshAdminMap);

  // Init
  setAuthTab("login");
  loadVersion();

  // Resume session if token exists
  (async () => {
    if (!token) return;
    try {
      await enterGame();
    } catch (error) {
      if (token) logout();
      authMsg.textContent = error.message;
    }
  })();
})();
