for (const element of document.querySelectorAll("[data-hide]")) element.hidden = true;

const device = document.getElementById("device");
device?.addEventListener("change", () => device.form.submit());

for (const button of document.querySelectorAll(".copy")) {
  button.hidden = false;
  button.addEventListener("click", async () => {
    const source = button.parentElement.querySelector("textarea, code");
    const text = source.value ?? source.textContent;
    const label = button.textContent;
    await navigator.clipboard.writeText(text);
    button.textContent = document.body.dataset.copied;
    setTimeout(() => { button.textContent = label; }, 2000);
  });
}

const rounds = 600000;

const base64 = (buffer) => {
  let text = "";
  for (const byte of new Uint8Array(buffer)) text += String.fromCharCode(byte);
  return btoa(text);
};

// lock encrypts the kit inside this browser. The password never leaves it.
async function lock(page, shell, password) {
  const salt = crypto.getRandomValues(new Uint8Array(16));
  const iv = crypto.getRandomValues(new Uint8Array(12));
  const material = await crypto.subtle.importKey("raw", new TextEncoder().encode(password), "PBKDF2", false, ["deriveKey"]);
  const key = await crypto.subtle.deriveKey({ name: "PBKDF2", hash: "SHA-256", salt, iterations: rounds },
    material, { name: "AES-GCM", length: 256 }, false, ["encrypt"]);
  const data = await crypto.subtle.encrypt({ name: "AES-GCM", iv }, key, new TextEncoder().encode(page));
  const sealed = [rounds, base64(salt), base64(iv), base64(data)].join(".");
  return shell.replace('<template id="sealed">', () => `<template id="sealed">${sealed}`);
}

const form = document.getElementById("kit");
if (form) {
  form.hidden = false;
  const password = document.getElementById("password");
  const problem = document.getElementById("problem");
  document.getElementById("show").addEventListener("change", (event) => {
    password.type = event.target.checked ? "text" : "password";
  });
  form.noValidate = true;
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    problem.textContent = "";
    if (password.value && password.value.length < 8) {
      problem.textContent = form.dataset.short;
      password.focus();
      return;
    }
    if (password.value && !globalThis.crypto?.subtle) {
      problem.textContent = form.dataset.unavailable;
      return;
    }
    let page = await (await fetch(form.dataset.file)).text();
    if (password.value) page = await lock(page, await (await fetch(form.dataset.lock)).text(), password.value);
    const link = document.createElement("a");
    link.href = URL.createObjectURL(new Blob([page], { type: "text/html" }));
    link.download = "notes.html";
    link.click();
  });
}
