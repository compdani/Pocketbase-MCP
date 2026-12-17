app.routes.settingsPage(
    { id: "pbmcp-models", label: "MCP Models", icon: "ri-robot-line" },
    renderModelSettings,
);

function element(tag, properties = {}, ...children) {
    const node = Object.assign(document.createElement(tag), properties);
    node.append(...children);
    return node;
}

let fieldSequence = 0;
function field(label, input) {
    input.id = "pbmcp-models-input-" + ++fieldSequence;
    return element("div", { className: "field m-b-sm" }, element("label", { htmlFor: input.id }, label), input);
}

function select(options, value) {
    const input = element("select");
    for (const [id, label] of options) {
        input.add(new Option(label, id));
    }
    input.value = value;
    return input;
}

function button(label, action, style = "secondary") {
    return element("button", { type: "button", className: "btn " + style, textContent: label, onclick: action });
}

function renderModelSettings() {
    const status = element("p");
    status.setAttribute("role", "status");
    const content = element("fieldset");
    const page = element("section", { className: "block" }, element("h2", {}, "Chat models"), status, content);

    let providersPath;
    let catalog;
    const send = (path, method = "GET", body) => app.pb.send(path, { method, body, requestKey: null });
    const providers = (suffix = "", method, body) => send(providersPath + suffix, method, body);

    async function run(action, message = "") {
        if (content.disabled) return;
        content.disabled = true;
        status.textContent = message;
        try {
            await action();
        } catch (error) {
            status.textContent = error.response?.error?.message || error.response?.message || "Unable to complete the request.";
        } finally {
            content.disabled = false;
        }
    }

    async function load(selected = "", message = "") {
        providersPath ??= (await send("/api/pbmcp/model-settings")).providersPath;
        catalog = await providers();
        show(selected);
        status.textContent = message;
    }

    function show(selected) {
        const picker = select(
            [["", "Add a provider"], ...catalog.items.map(p => [p.id, p.label || p.id])],
            selected,
        );
        const editor = element("div");
        const choices = catalog.items.filter(p => p.enabled && (p.kind !== "codex" || p.signedIn))
            .flatMap(p => (p.models || []).map(m => [p.id + "::" + m.id, (p.label || p.id) + " / " + (m.label || m.id)]));
        const defaults = element("div", { className: "m-b-base" });
        if (choices.length) {
            defaults.append(choiceField("Default chat model", "default", "defaultChoice", choices));
        }
        if (catalog.titleChoice !== undefined) {
            const titles = [["off", "Off"], ["auto", "Use the chat model"], ...choices];
            defaults.append(choiceField("Conversation title model", "title", "titleChoice", titles));
        }
        content.replaceChildren(defaults, field("Provider", picker), editor);
        picker.onchange = () => show(picker.value);
        editProvider(editor, catalog.items.find(p => p.id === selected));
    }

    function choiceField(label, action, setting, options) {
        const current = catalog[setting];
        const input = select([["", "Choose a model"], ...options], current || "");
        if (input.selectedIndex < 0) {
            const label = current === "first-message" ? "Use the first message" : current + " (unavailable)";
            input.add(new Option(label, current, true, true), 0);
        }
        return element("div", { className: "m-b-base" }, field(label, input), button("Save " + label.toLowerCase(), () => {
            if (!input.value || input.value === catalog[setting]) return;
            run(async () => {
                const [provider, ...model] = input.value.split("::");
                const body = model.length ? { provider, model: model.join("::") } : { mode: provider };
                const result = await providers("/actions/" + action, "POST", body);
                catalog[setting] = result[setting];
                status.textContent = label + " saved.";
            });
        }));
    }

    function editProvider(editor, saved) {
        const id = element("input", { required: true, pattern: "[a-z0-9][a-z0-9_\\-]{0,62}", value: saved?.id || "", readOnly: Boolean(saved) });
        const label = element("input", { value: saved?.label || "" });
        const kind = select([["openai", "OpenAI-compatible"], ["anthropic", "Anthropic"], ["codex", "ChatGPT plan"]], saved?.kind || "openai");
        kind.disabled = Boolean(saved);
        const enabled = element("input", { type: "checkbox", checked: saved?.enabled ?? true });
        const baseURL = element("input", { type: "url", value: saved?.baseURL || "", placeholder: "Use provider default" });
        if (saved?.kind === "codex") {
            baseURL.readOnly = true;
            baseURL.title = "Create a new ChatGPT plan provider to change its endpoint.";
        }
        const wire = select([["chat", "Chat Completions"], ["responses", "Responses"]], saved?.wireAPI || "chat");
        const key = element("input", { type: "password", autocomplete: "new-password", placeholder: saved?.hasApiKey ? "Key configured" : "" });
        const clearKey = element("input", { type: "checkbox" });
        const models = new Map((saved?.models || []).map(m => [m.id, m]));
        const modelIDs = element("textarea", { rows: 4, value: [...models.keys()].join("\n"), spellcheck: false });
        const defaultModel = select([], "");
        const modelList = () => [...new Set(modelIDs.value.split("\n").map(line => line.trim()).filter(Boolean))];
        function updateDefault(previous) {
            defaultModel.replaceChildren(new Option("First listed model", ""));
            for (const model of modelList()) {
                defaultModel.add(new Option(model, model));
            }
            defaultModel.value = modelList().includes(previous) ? previous : "";
        }
        updateDefault(saved?.defaultModel);
        modelIDs.oninput = () => updateDefault(defaultModel.value);

        const wireField = field("OpenAI API", wire);
        const keyField = field("API key", key);
        const clearField = field("Remove stored API key", clearKey);
        const clearHeaders = element("input", { type: "checkbox" });
        const names = saved?.headerNames || [];
        const headersField = field("Remove stored headers (" + names.join(", ") + ")", clearHeaders);
        headersField.hidden = names.length === 0;
        function updateKind() {
            wireField.hidden = kind.value !== "openai";
            keyField.hidden = kind.value === "codex";
            clearField.hidden = keyField.hidden || !saved?.hasApiKey;
        }
        kind.onchange = updateKind;
        updateKind();

        const actions = element("div", { className: "btns" });
        actions.append(element("button", { type: "submit", className: "btn", textContent: "Save provider" }));
        const providerPath = saved ? "/" + encodeURIComponent(saved.id) : "";
        if (saved) {
            actions.append(
                button("Discover models", () => run(async () => {
                    const found = await providers(providerPath + "/models/refresh", "POST", { save: false });
                    const ids = new Set(modelList());
                    for (const model of found.models) {
                        if (!models.has(model.id)) models.set(model.id, model);
                        ids.add(model.id);
                    }
                    modelIDs.value = [...ids].join("\n");
                    updateDefault(defaultModel.value);
                    status.textContent = found.models.length ? "Discovered models added to the form. Save to apply." : "The provider returned no models.";
                })),
                button("Delete provider", () => {
                    if (!window.confirm("Delete " + (saved.label || saved.id) + " and its models?")) return;
                    run(async () => {
                        await providers(providerPath, "DELETE");
                        await load("", "Provider deleted.");
                    });
                }, "danger"),
            );
        }
        const form = element("form", { autocomplete: "off" },
            field("Provider ID", id), field("Display name", label), field("Provider type", kind),
            field("Enabled", enabled), field("Base URL", baseURL), wireField, keyField, clearField, headersField,
            field("Model IDs (one per line)", modelIDs), field("Provider default model", defaultModel), actions,
        );
        if (saved?.lastError) {
            editor.append(element("p", { textContent: saved.lastError }));
        }
        editor.append(form);
        if (saved?.kind === "codex") {
            appendSignIn(editor, saved, providerPath);
        }
        form.onsubmit = event => {
            event.preventDefault();
            run(async () => {
                const body = {
                    id: id.value.trim(),
                    label: label.value.trim(),
                    kind: kind.value,
                    enabled: enabled.checked,
                    baseURL: baseURL.value.trim(),
                    models: modelList().map(model => models.get(model) || { id: model }),
                    defaultModel: defaultModel.value,
                };
                if (body.kind === "openai") body.wireAPI = wire.value;
                if (body.kind !== "codex" && (key.value || clearKey.checked)) {
                    body.apiKey = clearKey.checked ? "" : key.value;
                }
                if (clearHeaders.checked) body.headers = {};
                await providers(providerPath, saved ? "PATCH" : "POST", body);
                key.value = "";
                await load(body.id, "Provider saved.");
            });
        };
    }

    function appendSignIn(editor, provider, path) {
        const signIn = element("div", { className: "m-t-base" });
        editor.append(signIn);
        if (provider.signedIn) {
            signIn.append(element("p", {}, provider.accountEmail || "Signed in to ChatGPT"));
            signIn.append(button("Sign out of ChatGPT", () => run(async () => {
                await providers(path + "/signout", "POST");
                await load(provider.id, "Signed out of ChatGPT.");
            })));
            return;
        }
        signIn.append(button("Connect ChatGPT", () => run(async () => {
            const { authUrl } = await providers(path + "/signin", "POST");
            const url = new URL(authUrl);
            if (url.protocol !== "https:" && url.protocol !== "http:") throw new Error("Invalid sign-in URL");
            const callback = element("input", { type: "url", autocomplete: "off" });
            signIn.replaceChildren(
                element("a", { href: url.href, target: "_blank", rel: "noopener noreferrer" }, "Open ChatGPT sign-in"),
                field("Paste the full redirect URL after signing in", callback),
                button("Complete sign-in", () => run(async () => {
                    if (!callback.value || !callback.reportValidity()) return;
                    await providers(path + "/signin/complete", "POST", { url: callback.value.trim() });
                    callback.value = "";
                    await load(provider.id, "Connected to ChatGPT.");
                })),
                button("Cancel", () => run(async () => {
                    await providers(path + "/signin/cancel", "POST");
                    show(provider.id);
                })),
            );
        })));
    }

    run(() => load(), "Loading model settings…");
    return page;
}
