"use strict";
const el = id => document.getElementById(id);
async function request(path, body, form = true) {
  const init = body === undefined ? {} : {method: "POST", headers: {"Content-Type": form ? "application/x-www-form-urlencoded" : "application/json"}, body: form ? new URLSearchParams(body) : JSON.stringify(body)};
  const response = await fetch("/oauth/" + path, init);
  if (!response.ok) throw new Error("Owner request not completed. Restart sign-in if necessary.");
  return response.json();
}
async function ceremony(kind, bootstrap = "") {
  try {
    const options = await request("begin", {kind, bootstrap});
    el("bootstrap").value = "";
    // Native WebAuthn; the browser/OS—not Cypher—handles biometric/PIN verification.
    const publicKey = kind === "register"
      ? PublicKeyCredential.parseCreationOptionsFromJSON(options.publicKey)
      : PublicKeyCredential.parseRequestOptionsFromJSON(options.publicKey);
    const credential = kind === "register" ? await navigator.credentials.create({publicKey}) : await navigator.credentials.get({publicKey});
    if (!credential) throw new Error("No passkey was returned.");
    await request("finish", credential.toJSON(), false);
    await status();
  } catch (_) { el("message").textContent = "Passkey ceremony not completed. Retry using your device."; }
}
function item(list, label, action, id) {
  const li = document.createElement("li");
  li.textContent = label + " ";
  if (action) {
    const button = document.createElement("button");
    button.textContent = action === "grant" ? "Revoke" : "Retire";
    button.onclick = async () => {
      if (!confirm(button.textContent + " this " + action + "?")) return;
      try { await request("retire", {kind: action, id}); if (action === "passkey") location.assign("/oauth/owner"); else await status(); }
      catch (_) { el("message").textContent = "Retirement not completed."; }
    };
    li.append(button);
  }
  list.append(li);
}
async function status() {
  const s = await request("status");
  el("enroll").hidden = s.enrolled;
  el("login").hidden = !s.enrolled || s.verified;
  el("consent").hidden = !s.verified || !s.authorize;
  el("manage").hidden = !s.verified || s.authorize;
  el("message").textContent = s.verified ? "Owner verified." : s.enrolled ? "Use your registered passkey." : "Enter the protected enrollment code from your installation administrator.";
  if (s.authorize) {
    el("client").textContent = "Registered client: " + s.client;
    el("resource").textContent = "Resource: " + s.resource;
    el("redirect").textContent = "Registered callback: " + s.redirect;
    el("scopes").textContent = "Requested permissions: " + s.requested_scopes;
    el("csrf").value = s.csrf || "";
  }
  if (s.verified && !s.authorize) {
    el("grants").replaceChildren();
    for (const g of s.grants) item(el("grants"), g.client + " — " + g.scopes.join(", "), "grant", g.id);
    el("passkeys").replaceChildren();
    for (const [i, key] of s.passkeys.entries()) item(el("passkeys"), "Passkey " + (i + 1) + (key === s.current_passkey ? " (signed in)" : ""), key === s.current_passkey ? null : "passkey", key);
  }
}
el("register").onclick = () => ceremony("register", el("bootstrap").value);
el("add").onclick = () => ceremony("register");
el("login").onclick = () => ceremony("login");
el("logout").onclick = async () => { await request("logout", {}); location.assign("/oauth/owner"); };
status().catch(() => { el("message").textContent = "Owner sign-in unavailable. Reopen this page."; });
