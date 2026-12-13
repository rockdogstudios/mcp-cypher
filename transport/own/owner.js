"use strict";
const el = id => document.getElementById(id);
let csrf = "";
function message(text, tone = "neutral") {
  el("message").textContent = text;
  el("message").dataset.tone = tone;
}
async function request(path, body, form = true) {
  const init = body === undefined ? {} : {method: "POST", headers: {"Content-Type": form ? "application/x-www-form-urlencoded" : "application/json"}, body: form ? new URLSearchParams(body) : JSON.stringify(body)};
  const response = await fetch("/oauth/" + path, init);
  if (!response.ok) throw new Error("Owner request not completed. Restart sign-in if necessary.");
  return response.json();
}
async function ceremony(kind, bootstrap = "") {
  try {
    // The agent prepares the hidden value privately. Clear it before sending
    // the existing same-origin request, even if the request is refused.
    el("bootstrap").value = "";
    const options = await request("begin", {kind, bootstrap});
    // Native WebAuthn; the browser/OS—not Cypher—handles biometric/PIN verification.
    const publicKey = kind === "register"
      ? PublicKeyCredential.parseCreationOptionsFromJSON(options.publicKey)
      : PublicKeyCredential.parseRequestOptionsFromJSON(options.publicKey);
    const credential = kind === "register" ? await navigator.credentials.create({publicKey}) : await navigator.credentials.get({publicKey});
    if (!credential) throw new Error("No passkey was returned.");
    await request("finish", credential.toJSON(), false);
    await status();
  } catch (_) { message("Passkey ceremony not completed. Retry using your device.", "error"); }
}
// Presentation only: preserve the existing grant/passkey retirement action.
function item(list, label, action, id, {details = "", current = false} = {}) {
  const li = document.createElement("li");
  li.className = "ledger-row";
  const summary = document.createElement("div");
  summary.className = "item-label";
  const name = document.createElement("span");
  const labelId = list.id + "-label-" + list.children.length;
  name.id = labelId;
  name.textContent = label;
  summary.append(name);
  if (current) {
    const state = document.createElement("span");
    state.className = "current-label";
    state.textContent = "Signed in";
    summary.append(state);
  }
  if (details) {
    const description = document.createElement("p");
    description.className = "item-details";
    description.textContent = details;
    summary.append(description);
  }
  li.append(summary);
  if (action) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "button retire-button";
    button.textContent = action === "grant" ? "Revoke" : "Retire";
    button.setAttribute("aria-describedby", labelId);
    button.onclick = async () => {
      if (!confirm(button.textContent + " this " + action + "?")) return;
      try { await request("retire", {kind: action, id, csrf}); if (action === "passkey") location.assign("/oauth/owner"); else await status(); }
      catch (_) { message("Retirement not completed.", "error"); }
    };
    li.append(button);
  }
  list.append(li);
}
function renderScopes(value) {
  const scopes = el("scope-values");
  scopes.replaceChildren();
  const list = value.split(" ").filter(Boolean);
  list.forEach((scope, index) => {
    if (index) scopes.append(" ");
    const token = document.createElement("span");
    token.className = "scope-token";
    token.textContent = scope;
    scopes.append(token);
  });
}
async function status() {
  const s = await request("status");
  el("enroll").hidden = s.enrolled;
  el("login").hidden = !s.enrolled || s.verified;
  el("consent").hidden = !s.verified || !s.authorize;
  el("manage").hidden = !s.verified || s.authorize;
  // Headings follow only the existing server-confirmed states.
  const view = !s.enrolled ? "enroll" : !s.verified ? "login" : s.authorize ? "consent" : "manage";
  document.body.dataset.view = view;
  el("page-title").textContent = {
    enroll: "Create your passkey.",
    login: "Sign in.",
    consent: "Approve agent access?",
    manage: "Access & permissions."
  }[view];
  message(s.verified ? "Owner verified." : s.enrolled ? "Use your registered passkey." : "Confirm your device to continue.", s.verified ? "verified" : "neutral");
  csrf = s.csrf || "";
  if (s.authorize) {
    el("client").textContent = s.client;
    el("resource").textContent = s.resource;
    el("redirect").textContent = s.redirect;
    renderScopes(s.requested_scopes);
    el("csrf").value = csrf;
  }
  if (s.verified && !s.authorize) {
    el("grants").replaceChildren();
    el("grants-empty").hidden = s.grants.length !== 0;
    for (const g of s.grants) item(el("grants"), g.client, "grant", g.id, {details: g.scopes.join(", ")});
    el("passkeys").replaceChildren();
    for (const [i, key] of s.passkeys.entries()) item(el("passkeys"), "Passkey " + (i + 1), key === s.current_passkey ? null : "passkey", key, {current: key === s.current_passkey});
  }
}
el("register").onclick = () => ceremony("register", el("bootstrap").value);
el("add").onclick = () => ceremony("register");
el("login").onclick = () => ceremony("login");
el("logout").onclick = async () => { await request("logout", {csrf}); location.assign("/oauth/owner"); };
status().catch(() => { message("Owner sign-in unavailable. Reopen this page.", "error"); });
