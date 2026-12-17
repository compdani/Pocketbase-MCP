# @pocketbase-mcp/chat-client

Dependency-free browser client and framework-neutral controller for the MCP chat
HTTP API (protocol v1). Plain ES modules plus hand-written type declarations; it
runs in browsers and in Node 22 using only standard web APIs.

## Install

```sh
npm install https://codeload.github.com/compdani/pocketbase-mcp-chat-client/tar.gz/refs/tags/v0.3.1
```

Chat client v0.3.1 works with PocketBase MCP backend v0.1.8 and later. Tool
hints and `listTools` need backend v0.3.0 with `ToolHints` on; against an
older server they are simply not sent. On-demand OpenUI discovery requires
backend v0.3.3 or later. Standalone prompts still work on earlier servers.

## Usage

```js
import PocketBase from 'pocketbase';
import { ChatClient, ChatController } from '@pocketbase-mcp/chat-client';

const pb = new PocketBase('https://example.com');

const client = new ChatClient({
  baseUrl: 'https://example.com',
  // getToken runs before EVERY request. Never capture the token once.
  getToken: () => pb.authStore.token,
});

const chat = new ChatController({
  client,
  storageKey: {
    appUrl: pb.baseURL,
    mount: '/',
    authCollectionId: pb.authStore.record?.collectionId,
    userId: pb.authStore.record?.id,
  },
});

// Every state change dispatches "change" with no payload.
chat.addEventListener('change', () => render(chat.state));
await chat.init();
await chat.open('conversation-id');
await chat.send('Hello', { model: chat.state.choice || 'gpt-4.1' });
```

`chat.state` is an immutable snapshot:

```js
{
  status: 'idle' | 'loading' | 'ready' | 'error',
  conversations, nextCursor,
  activeConversationId, messages,
  transcript,      // one entry per message part (text, tool, notice, attachment)
  proposals,       // ChatProposalEntry[]: open proposals + live updates/outcomes
  pendingUploads,  // uploaded attachments not sent yet
  turn,            // TurnView | null: live text, tools, usage, proposals, lastSeq
  running, error,
  features,        // { proposals, uploads } from /status
  limits, models,  // models is the legacy flat list
  choices,         // ChatModelChoice[]: provider/model pairs from /status
  defaultChoice,   // the server's default choice id
  choice,          // the picker's current choice id
  context,         // how full the open conversation is, or null (see below)
}
```

## List sync

The conversation list follows the server without the host doing anything:

- after every turn ends (the server has moved the conversation's `updatedAt`
  and may have titled it);
- when the page becomes visible or the window regains focus;
- every `intervalMs` (60 s) while the page is visible;
- whenever another controller for the same account (another element on the
  page, such as a side panel next to a full chat page, or another tab) creates,
  renames, deletes or sends. They talk over a `BroadcastChannel` named after
  the account key, so another account never hears it.

`refreshConversations()` does the same on demand. It merges the first page
over what is loaded: new and renamed rows appear, rows the page covers but no
longer returns are dropped, and rows loaded with `loadMore()` stay. If the open
conversation is missing, it is cleared only after the server answers 404 for
it. A refresh that raced a local write reads the list again rather than undo
the write.

```js
new ChatController({ client, storageKey, sync: { intervalMs: 30000 } });
new ChatController({ client, storageKey, sync: false }); // only after-turn refreshes
```

`startDraft()` leaves the open conversation without creating one; the next
`send()` (or the binding's first message) creates it. The binding's **New
chat** uses it, so pressing it twice leaves no empty conversations behind.

Call `chat.setAccount({ appUrl, mount, authCollectionId, userId })` whenever the
signed-in user can change. A different key aborts in-flight requests, clears all
state and reloads, so one user's data is never shown to another.

## Provider choices

With a provider catalog, `/status` returns labelled `choices` such as
`{ id: "codex-work::gpt-5-codex", provider: "codex-work", model: "gpt-5-codex",
label: "GPT-5 Codex", group: "Codex (work plan)" }`. The controller keeps them
in `state.choices`, sets `state.choice` to the server default, and resolves the
picker's value to `{ provider, model }` on `send()`. A choice id is opaque;
`agent-panel` receives labelled objects and emits the chosen id. Without a
catalog the old `models` strings and a plain `model` value still work.

A choice may list `efforts` (reasoning effort levels, lowest first).
`send(text, { effort: 'high' })` sends one with the turn, but only when the
resolved choice lists it; otherwise it is dropped and the model's default
applies. The agent-panel binding adds a "Reasoning effort" entry to the
element's options menu while the selected model has efforts ("Model default"
sends none), keeps any options the host set itself, and passes the pick on
each `agent-submit`. `effortOptionFromState(state, model)` returns that entry.

## Tool hints

When the server reports `features.toolHints`, a page can suggest tools for
each send: names to load and mention to the model, and topics to search for
([chat.md section 13](https://github.com/compdani/pocketbase-mcp/blob/master/docs/chat.md#13-tool-discovery-and-tool-hints)).
Hints only point at tools the user already has; unknown names are ignored.

```js
const chat = new ChatController({
  client,
  // Read once per send, like `context`.
  toolHints: () => ({ tools: ['update_listings'], topics: ['listings'] }),
});
await chat.send('raise the price to 40', { toolHints: { tools: ['fetch_orders'] } }); // overrides

// A tool picker: the user's tools, ranked for what they typed.
const { tools } = await client.listTools({ q: 'refund', limit: 8 });
```

`state.context.tools` (`{ offered, available, tokens, discovery }`) reports how
many tool definitions the latest request carried.

## Context window

When the server manages the model's context window (`features.contextManagement`,
see [chat.md section 11](https://github.com/compdani/pocketbase-mcp/blob/master/docs/chat.md#11-context-window-and-summaries)),
`state.context` is `{ tokens, window, estimated, summarizedThrough,
summarizedAt, compacting, canCompact }`. It comes with the conversation on
`open()`, is refreshed after every turn, and is null for a draft or an older
server. While a background summary is being written (`compacting`), the
controller re-reads it every 3 seconds until it lands.

```js
await chat.compact();       // POST /conversations/{id}/compact; null on failure (see state.error)
await chat.refreshContext(); // GET /conversations/{id}/context
```

`compact()` sets `context.compacting` while it runs. A refusal (`too_soon`
within 30 s of the last summary, `active_turn`, `conflict`) keeps the last
numbers and puts the error in `state.error`. The client methods are
`client.getContext(id)` and `client.compactConversation(id)`.

`bindAgentPanel` shows it: agent-panel 0.5 draws a ring in the composer once
60% of the window is used, with a card whose **Compact** button calls
`compact()`. With `{ contextUsage: 'slot' }`, older agent-panel versions get a
small "72% context" button in the `composer-actions` slot instead (click to
compact); `{ contextUsage: false }` shows nothing. The transcript gets a thin
"Earlier messages are summarized for the model" divider (a `context-marker`
entry) after the last summarized message.

## Page context

When the server turns on `TurnContext`, `/status` reports `features.context`
and each turn may carry a plain object describing the user's page. Give the
controller a `context` function; it is read once per send (retries reuse the
same value), at the moment `send()` is called, before any upload, so it
describes the page the person sent from even if they move on while the send
is in flight. It is skipped only when the server is known not to take
contexts; a send made before `/status` answers waits for it instead of
dropping the context. `chat.readContext()` reads it early (the binding does
this before creating a conversation) and its result can be passed as
`send(text, { context })`:

```js
const chat = new ChatController({
  client,
  context: () => ({ screen: 'campaign-editor', campaignId, editorRevision: editor.revision, selection: editor.selectedText() }),
});
await chat.send('Tighten the intro'); // sends the context above
await chat.send('Hi', { context: { screen: 'dashboard' } }); // overrides it
```

The server decides what the context changes (the system prompt, the limits);
it never grants access by itself. A server can refuse a turn for its context
with `400 turn_refused`, which surfaces as a `ChatApiError` with the server's
message.

## API

### `ChatClient`

| Method | HTTP |
| --- | --- |
| `status()` | `GET /status` |
| `listConversations({ limit, cursor, target })` | `GET /conversations` |
| `createConversation({ title, target })` | `POST /conversations` |
| `getConversation(id, { limit, cursor })` | `GET /conversations/{id}` |
| `renameConversation(id, title)` | `PATCH /conversations/{id}` |
| `deleteConversation(id)` | `DELETE /conversations/{id}` |
| `getContext(id)` | `GET /conversations/{id}/context` |
| `compactConversation(id)` | `POST /conversations/{id}/compact` |
| `importConversation({ sourceId, title, createdAt, messages })` | `POST /conversations/actions/import` |
| `submitTurn(id, { text, provider, model, attachments, idempotencyKey })` | `POST /conversations/{id}/turns` |
| `getTurn(id)` | `GET /turns/{id}` |
| `cancelTurn(id)` | `POST /turns/{id}/cancel` |
| `streamTurn(id, { after, signal, onEvent, onHeartbeat })` | `GET /turns/{id}/events` |
| `getProposal(id)` | `GET /proposals/{id}` |
| `decideProposal(id, { decision, revision, arguments })` | `POST /proposals/{id}/decision` |
| `reportOutcome(id, { revision, status, editorRevision, hunks, message })` | `POST /proposals/{id}/outcome` |
| `uploadFile(conversationId, file, name?)` | `POST /uploads` (multipart) |
| `getUploadMeta(id)` | `GET /uploads/{id}/meta` |
| `downloadUpload(id)` | `GET /uploads/{id}` (returns a `Blob`) |

`submitTurn` returns `{ turn, created }` and generates an `Idempotency-Key` when
none is given. `streamTurn` resolves with `{ lastSeq, terminal }`; a stream that
ends without a terminal event is a normal end, not an error.

Errors are typed: `ChatApiError` (`status`, `code`, `message` from the server
envelope), `ResyncRequiredError` (a 409 `resync_required`), `ChatNetworkError`
(the request never reached a response) and `ChatProtocolError` (a version or
framing violation). A decision or outcome conflict (409 `conflict`, `stale`,
`expired`) also carries the authoritative stored proposal as
`err.proposal`; adopting it avoids a second request.

`uploadFile` sends `multipart/form-data` with exactly the server's field names,
`conversationId` and `file`, so the Content-Type boundary is generated by
`fetch`. `downloadUpload` authenticates with the Authorization header and
returns the bytes as a `Blob`; no token is ever placed in a URL.

## Proposals

`chat.state.proposals` merges the conversation's open proposals from
`GET /conversations/{id}` with every live `proposal.created` / `proposal.updated`
event. Merging is by id with the newest revision winning, so an out-of-order
frame can never undo a newer state and no proposal is ever duplicated. Terminal
states (`rejected`, `expired`, `succeeded`, `failed`, `unknown`, `applied`,
`stale`) stay visible through the rest of the view — the next `open()` is
authoritative again — so a user sees what happened to the change they reviewed.
`chat.state.decidedProposals` holds the conversation's most recent decided
proposals from the server (at most 50), so a reopened conversation can still
show what a decision did; nothing in it can be decided.

```js
// Approve or reject at exactly the revision on screen.
const { proposal, replayed, error } = await chat.decide('proposal-id', 'approve');

// A 409 conflict is not thrown: the stored proposal is adopted and `error`
// carries the server's code and message for that proposal row.
if (error) renderConflict(proposal, error);
```

`decide()` uses the revision currently in state. On a 409, or a 422 `refused`
(the tool refused the approved change before writing anything, and the
proposal is pending again), it adopts `err.proposal`, records the message on
that entry (`proposal.error`) and resolves with `error` set; the rest of the
view is untouched. Every other failure throws.

`reportOutcome(proposalId, { status, editorRevision, hunks, message })` records
what a browser editor did with an approved editor proposal. It is an
acknowledgement of a local draft, never proof that anything was saved.

## Editor adapter

Editor proposals (`location: 'editor'`) are applied by the host page, never by
the server. Pass an adapter to the controller:

```js
const chat = new ChatController({
  client,
  storageKey,
  editor: {
    snapshot: () => ({ editorId: 'note-1', revision: currentRevision }),
    validatePatch: (proposal) => patchStillApplies(proposal), // false => stale
    applyPatch: (proposal) => {
      const revision = applyLocally(proposal.arguments);
      return { revision, hunks: [{ id: 'h1', status: 'applied' }] };
    },
    undo: (token) => undoLocally(token), // host-owned
  },
});
```

Approving an editor proposal calls `validatePatch(proposal)`:

- not applicable → the controller reports `stale` (with the editor's revision
  when `snapshot()` names one);
- applicable → `applyPatch(proposal)`, then reports `applied` with the returned
  revision (and hunks);
- `applyPatch` throws → reports `failed` with its message.

The outcome replaces the proposal in state, so the UI shows exactly what was
recorded. Nothing here saves anything: saving stays in the app's own protected
API. Approving an editor proposal without an adapter is refused client-side with
`code: 'editor_unavailable'`.

## Attachments

```js
// 1. Validate and upload; a conversation is created first when none is open.
const uploads = await chat.attach(fileInput.files);

// 2. Send with the pending uploads, upload ids, or fresh File/Blob values.
await chat.send('Summarise this', { attachments: uploads.map((u) => u.id) });
```

`attach()` checks the client-known limits from `/status` before uploading:
`limits.attachmentTypes`, `limits.maxUploadBytes` and
`limits.maxAttachmentsPerTurn`. A refusal throws a `ChatApiError` with the
server's own code (`unsupported_media`, `payload_too_large`, `invalid_attachment`)
so a UI branches on one set of codes. The server re-validates every file and
assigns the MIME type from its bytes.

With a provider catalog, `limits.attachmentTypes` is the union every ready
model accepts. Pass `attach(files, { model })` (a choice id or model id) to
check against one model instead. `send()` always checks new files against the
model it sends to, and the server refuses a turn whose model can't read an
attachment with `unsupported_attachment`.

`send(text, { attachments })` accepts upload ids and `File`/`Blob` values; blobs
are uploaded first. Uploads stay in `state.pendingUploads` until a turn accepts
them, and `clearAttachments()` drops them. An account switch clears both
proposals and pending uploads.

The agent-panel binding turns `agent-submit`'s files into that argument, mirrors
`/status`'s type/size/count limits onto the composer, and renders the stored
attachment of each user message as a chip. A chip downloads through
`downloadUpload`, so the bearer token stays in the `Authorization` header and
there is never a public or data URL in the transcript.

## Transcript entries

`state.transcript` is one entry per message part:
`{ id: "<messageId>:<index>", messageId, role, turnId, createdAt, ...part }`.
That makes a notice message (`role: 'notice'`, part type `proposal_outcome`,
with `proposalId`, `state`, `tool` and the server-built `text`) and an
`attachment` part (`uploadId`, `name`, `mime`) ordinary entries a host can
render, instead of making every consumer walk `messages[].parts` itself.
`transcriptFromMessages(messages)` is exported for custom hosts.

### `ChatController`

`init`, `loadMore`, `refreshConversations`, `open`, `newConversation`,
`startDraft`, `rename`, `remove`, `send`,
`attach`, `clearAttachments`, `decide`, `reportOutcome`, `stop`, `setAccount`,
`dispose`, plus `whenSettled()` for tests and shutdown.

### `bindAgentPanel` / entry mapping

> **Requires agent-panel v0.4.0 or later; v0.5.1 recommended.** Install it with
> `npm install github:compdani/agent-panel#v0.5.1`. 0.4.0 adds the panel's
> conversation switcher (`conversations-menu`, with delete), the built-in
> "Load more" (`has-more` / `agent-load-more`), and the panel's
> `conversations` / `active` properties that the list sync writes. With 0.3.x,
> `<agent-panel>` shows no conversation list and the page's list has no
> "Load more". 0.4.1 changes only the panel's look: the switcher becomes the
> header title (with New chat beside Close), the `switcher-end` slot and the
> `floating` attribute are new, and the binding needs no change for them.
> 0.5.0 adds the composer's context ring (`contextUsage`, `agent-compact`),
> which the binding fills from `state.context`; older versions show no ring.

Binds one controller to one `<agent-panel>` or `<agent-page>` from
[`agent-panel`](https://github.com/compdani/agent-panel). The element is passed
in, so this module imports nothing and the two packages stay independent.

```js
import 'agent-panel/page';                       // defines <agent-page>
import { bindAgentPanel } from '@pocketbase-mcp/chat-client/agent-panel';

const page = document.querySelector('agent-page');
page.renamable = true;                            // the page owns the title UI
const chat = new ChatController({ client, storageKey });
const binding = bindAgentPanel(page, chat);
await chat.init();

// Later, when signing out or unmounting:
binding.unbind();
chat.dispose();
```

A side panel gets the same list with agent-panel's switcher: the header's
title becomes the open conversation's title and a chevron, opening a dropdown
of conversations (each with its date and Delete), with New chat beside Close.
`heading` is shown only while there are no conversations yet; put a fixed mark
in `header-start` (it stays before the switcher), and actions under the list in
`switcher-end`. `floating` (0.4.1) draws the panel as a card over the page:

```html
<agent-panel heading="Assistant" conversations-menu floating closable>
  <span slot="header-start" aria-hidden="true">✦</span>
  <button slot="switcher-end" type="button">Open in the full page</button>
</agent-panel>
```

```js
import 'agent-panel';
const panel = document.querySelector('agent-panel');
bindAgentPanel(panel, new ChatController({ client, storageKey }));
```

Give the panel its own controller even when a page is open too: the two keep
their lists in step (see [List sync](#list-sync)).

On every controller `change` it writes:

| Property | Value |
|---|---|
| `entries` | The transcript, the live turn, notices and proposals, in agent-panel's entry shape (below). |
| `running` | `state.running`, or a submit still on its way (creating the conversation, uploading, submitting). |
| `disabled` | Set while `features.ready` is false (only when the binding set it; see below). |
| `error` | A plain-language line mapped from `state.error` (and a failed turn's error). Raw server messages are never shown. |
| `models` | `state.models`, for the model menu. |
| `no-attachments`, `accept`, `max-file-size`, `max-files` | Attachment attributes mirrored from `/status` once it answers; `no-attachments` when uploads are off or no type is accepted. |
| `conversations`, `active`, `hasMore` | The list rows, the selected id, and whether "Load more" shows (`nextCursor`). On `<agent-page>` and `<agent-panel>` (shown with its `conversations-menu` attribute). |
| `heading` | Page only: the open conversation's title. A panel keeps the heading the host gave it (with `conversations-menu`, the switcher shows the conversation's title in its place). |

Entry shapes follow agent-panel's `element.d.ts`, plus two custom types the
binding registers with `defineEntry()`:

```js
{ id, type: 'text', role: 'user' | 'assistant', content, references? }
{ id, type: 'tools', tools: [{ id, name, status: 'running' | 'completed' | 'failed', detail? }] }
{ id, type: 'notice', content, proposalId?, state?, tool?, isError?, result?, proposal? }
{
  id, type: 'proposal', proposalId, tool, summary, state, location, revision,
  error, status, detail, warnings, canDecide, proposal,
}
```

- Transcript messages become text entries, and each assistant message that
  called tools becomes one tools entry. Tool results in `role: 'tool'`
  messages move the call to `completed` or `failed`.
- A `role: 'notice'` message (`proposal_outcome`) becomes a small system line,
  never a user or assistant bubble.
- An `attachment` part becomes a chip on its user message (`references`, type
  `attachment`, id = upload id, label = stored file name, plus `mime`). No
  bytes and no data URLs go into the panel; a chip click downloads through the
  client. A message with only attachments is a chip-only entry.
- A proposal entry's `proposal` is the whole stored proposal (arguments,
  result, timestamps), and a notice carries the decision's stored `result`
  plus the whole `proposal` when the controller has it (decided ones
  included, so after a reopen too). A host renderer
  (`element.defineEntry('proposal' | 'notice', render)` after binding) can
  draw an "Open" link from them.
- A `context` part (StoreContext) shows nothing by default; with
  `options.contextReferences(context, message)` the binding adds the chips
  it returns to that user message. Give them a `label` and a type other than
  `attachment`; a click is the element's `agent-reference-open`.
- Proposals follow the transcript: pending ones show **Approve**/**Reject**;
  every state has its own plain line ("applying on the server…", "applied in
  the editor — not saved yet", "may or may not have applied — check before
  retrying", and so on). An approval never reads as a save.
- The live turn adds only what the transcript does not have yet: the streaming
  text arrives incrementally, a running tool shows a spinner, and both are
  replaced by canonical messages after the terminal reload.
- The message just submitted is echoed as a user bubble until the reloaded
  transcript contains it, so the first second of a turn is not empty.
- Expand a tool row to inspect `detail`: the supplied `arguments`, returned
  `result`, and `error` message when available. These details are retained during
  streaming and restored from the saved transcript on reopen.

Events handled:

| Element event | Action |
|---|---|
| `agent-submit` | `controller.send(text, { model, effort, attachments })`, where `detail.model` is a choice id (or a model id), `effort` is `detail.options.effort` and `detail.attachments[].file` becomes the File list. Files are uploaded first; the event is cancelled so the chips survive until the turn is accepted, then they are removed. A failure keeps the chips (with an error state) and restores the draft. With no open conversation, one is created first (`options.autoCreate = false` disables that). |
| `agent-action` (`proposal-decision`) | `controller.decide(id, decision)`; the buttons in a proposal card emit this. A failure is shown in the panel's error banner. |
| `agent-action` (`attachment-download`) | Downloads one attachment, for a host-drawn chip. |
| `agent-reference-open` | Downloads an attachment chip (`type: 'attachment'`); other references are left to the host. |
| `agent-stop` | `controller.stop()`. |
| `agent-error-dismiss` | Forgets the binding's copy, so a repaint does not bring the banner back. |
| `agent-select-conversation` | `controller.open(id)`; the event is cancelled so the row does not navigate. |
| `agent-new-conversation` | `controller.startDraft()`: the first message creates the conversation. With `autoCreate: false`, `controller.newConversation()`. |
| `agent-delete-conversation` | `controller.remove(id)`. |
| `agent-rename` | `controller.rename(activeId, title)`; cancelled when no conversation is open. |
| `agent-model-change` | Repaints, so the options menu offers the newly selected model's efforts. |
| `agent-load-more` | `controller.loadMore()`. agent-panel 0.4.0+ emits it from the list's built-in "Load more" (shown while `hasMore`). `binding.loadMore()` does the same from code. |

Every submit reports how it ended exactly once, to `options.onSend(result)`
and as a bubbling `chat-send` event on the element: `{ status: 'accepted',
text, turn, created }`, `{ status: 'refused' | 'failed', text, code, error,
message }` (`refused` is the host's `Setup` hook, `turn_refused`; `message`
is the line the binding shows) or `{ status: 'cancelled', text }` (superseded
by an account switch or disposal). A submit the binding refuses itself
(attachments with no text, or attachments on a server without uploads)
reports `failed` with code `attachment_text_required` or
`attachments_unsupported`. Nothing is reported after `unbind()`. A new
submit clears the previous banner and hides the last error and the last
turn's failure while the new message is on its way.

From a submit until the server accepts the turn (or the send fails), the
element counts as `running`, so it refuses another submit itself; one that
still arrives is reported as `failed` with code `busy` and never sent. The
controller has the same signal as `state.sending`, set synchronously by
`send()`. After a submit fails or is refused before it was accepted, the
binding puts the draft and its references back (unless something was typed
meanwhile); `restoreDraft: false` turns that off. Stop does nothing until a
turn is running.

While `/status` reports `features.ready: false` (no model provider set up),
the binding disables the composer and shows the `no_provider` line, and
enables it again once a provider appears. A composer the host disabled stays
disabled; `disableWhenNotReady: false` leaves the composer to the host.

`options.errorText(code, text, error)` replaces any error line the binding
shows, proposal cards included, for translations: return a string to use it, anything else keeps the
English. `code` is what `errorCode(error)` returns (the error's own code when
the binding knows it, `network`, `timeout` or `resync_required` from the
message, else `unknown`), or one of the binding's own `attachments_unsupported`,
`attachment_text_required`, `upload_failed` and `download_unavailable`.
`no_provider` (no model provider set up; `/status` reports
`features.ready: false`) reads "AI isn't set up yet. Ask an administrator to
add a model provider."

Other `agent-action` kinds are ignored. Downloads use the `ChatClient` passed
as `options.client`, then the controller's own client, and can be replaced with
`options.download(uploadId, reference)`. `options.registerEntries: false` skips
the automatic `defineEntry()` calls; `registerProposalEntry(element)` does the
same thing explicitly (agent-panel keeps renderers per instance, so pass it an
element, not the class).

`unbind()` removes every listener and stops writing to the element. The pure
helpers are exported for tests and custom hosts: `entriesFromState(state,
{ pendingText, contextReferences })`, `proposalEntryOf(proposal)`,
`proposalEntriesFromState(state)`, `proposalErrorText(error)`,
`errorText(error)`, `errorCode(error)`, `conversationsFromState(state)`, `hasConversationList(element)`,
`modelsFromState(state)`, `effortOptionFromState(state, model)` and
`isPageElement(element)`, `contextUsageFromState(state)` and
`renderContextMarkerEntry(entry)`. `errorText` maps the failure codes a failed
turn records (`provider_error`, `max_steps`, `context_too_long`,
`internal_error`, …) to plain language and never shows raw server text.

### `parseSSE` / reducer helpers

```js
import { parseSSE } from '@pocketbase-mcp/chat-client/sse';
import { createTurnView, applyEvent } from '@pocketbase-mcp/chat-client/reducer';
```

`parseSSE(body, { signal, maxEventBytes, onComment })` yields `{ id, event,
data }`. The reducer is an immutable port of the server's Go reducer:
duplicates return the same view, gaps throw `GapError`, a foreign turn throws
`ForeignTurnError`, and an event after a terminal state throws
`AfterTerminalError`.

## Guarantees

- **No token in URLs.** `getToken()` is called before every request and its
  value goes only in the `Authorization` header. Token query parameters are
  rejected by the server and never produced here.
- **Idempotent send.** A lost POST response is retried with the same
  `Idempotency-Key`, so it can never create a second turn.
- **Reconnect without replaying turns.** The controller reconnects the event
  stream from its last sequence; it never re-submits a turn. Idle streams (no
  event or heartbeat) reconnect with backoff.
- **Resync is explicit.** A 409 `resync_required` or a reducer gap reloads the
  turn and transcript, then polls until the turn is terminal.
- **Account switch clears state.** Account keys are percent-encoded per field,
  so different identities cannot collide, and late responses from the previous
  account are ignored.
- **Nothing is persisted.** Server history is canonical; this version has no
  `localStorage` history and no offline fallback.
- **No implied saves.** A proposal, an approval or a browser editor outcome is
  never presented as a saved write; only the server's recorded result is.
- **No dependencies.** `package.json` has no `dependencies` and no
  `devDependencies`; tests run with Node's built-in `node --test`.

## Scope

This is the v1.2 chat surface: conversations, turns, live text, tool progress,
usage, proposals with decisions and editor outcomes, and attachments. The
agent-panel binding maps all of it onto the existing `<agent-panel>` /
`<agent-page>` components, and `examples/chat/{plain,vue,svelte}` show it in
plain JS, Vue and Svelte.

## Tests

```sh
node --test
```

## Optional OpenUI responses

The `@pocketbase-mcp/chat-client/openui` entry point renders [OpenUI Lang](https://www.openui.com/docs/openui-lang/overview)
inside an agent panel or page. It supports the full default component library,
including cards and carousels, tables, charts, tabs, form fields and validation.
Compose dashboards with wrapping stacks. Only the optional entry point loads React.

Install the peers in the browser app and the environment that generates the prompt.

```sh
npm install @openuidev/react-ui@0.20.6 @openuidev/react-lang@1.3.1 react@19 react-dom@19 zod@4
```

In Vite, load the stylesheet for document-level popovers and pass its text into
the shadow tree. With another bundler, use its equivalent raw CSS import.

```js
import '@openuidev/react-ui/index.css';
import css from '@openuidev/react-ui/index.css?inline';
import { bindAgentPanel } from '@pocketbase-mcp/chat-client/agent-panel';
import { createOpenUI } from '@pocketbase-mcp/chat-client/openui';

const binding = bindAgentPanel(element, controller, { client, openUI: createOpenUI({ css }) });
// Call binding.unbind() when leaving the chat screen.
```

For tool-capable models, export the renderer spec at build time and load it
once in the PocketBase MCP server. This keeps the catalog out of ordinary
Agent page turns. Remove any previously generated OpenUI text from your
system prompt. Retain the rest of the application's instructions.

```js
import { openuiLibrary } from '@openuidev/react-ui/genui-lib';
console.log(JSON.stringify(openuiLibrary.toSpec())); // redirect to openui.json
```

Pass the file to `chat.LoadOpenUI` and set `RunnerConfig.OpenUI` on the
server, or set `TurnSetup.OpenUI` only for compatible pages. The runner
preloads common visual layouts and offers `find_ui` to load additional
signatures for one turn. Allow this name in any per-turn tool filter.
The Vue catalog adds about 1.1 KB on a plain turn including the lookup tool.
Re-export the spec when the library changes.

For a host that only accepts a system string, use the compact standalone
prompt (about 11 KB with the Vue catalog). It includes all signatures and
expects OpenUI on every reply. The full SDK prompt is still available.

```js
import { openUIPrompt } from '@pocketbase-mcp/chat-client/openui';
console.log(openUIPrompt());
// Or openUIPrompt(library, { mode: 'full' }) for SDK examples and rules.
```

The existing API streams and saves the program as assistant text. Start a
response with `root = Stack(...)` and put each statement on its own line.
A single openui or openui-lang fenced block also works. Other messages keep
their standard renderers. Clients without the extension see the source.
Unsubmitted form values are local to the mounted row.

### Link to records in the same tab

Automatic source citation guidance requires backend v0.3.4 or later.
Use `withSourceLinks` when a tool returns a path such as
`source.href = "/admin/campaigns/abc"`. Share the resulting library between
the spec exporter and the renderer. The navigator belongs to this library
instance, so panels can use different routers.

```js
import { createOpenUI, withSourceLinks } from '@pocketbase-mcp/chat-client/openui';

const library = withSourceLinks({
  basePath: '/admin',
  navigate: path => router.push(path), // optional SPA router
});
const openUI = createOpenUI({ css, library });
// In your build script, export JSON.stringify(library.toSpec()).
```

The model can now emit `root = Stack([SourceLink("View campaign", "/admin/campaigns/abc")])`.
Without a navigator the anchor opens in the same tab. Modified clicks retain
normal browser behavior. Pass `library: existingLibrary` to keep your extensions.
Replace an existing component named SourceLink before adding this one.

`sourceLinkPath(href, basePath)` returns the normalized path, query and fragment
or an empty string. Only root-relative paths under the configured prefix
(default `/admin`) qualify, including after resolving dot segments. Invalid
links and streaming links render as text. Choose a trusted route subtree.
The prefix check cannot verify that a record came from a tool or prevent a
host route from redirecting elsewhere. Enforce permissions in your app.
Ordinary Markdown links and URL actions keep their existing behavior.

Use `/` or a prefix such as `/admin/team` with no trailing slash. Each
segment accepts ASCII letters, digits, underscores, hyphens and tildes.
The navigator receives the full path. Strip the prefix once if your router
already supplies it. Hash routers must validate the fragment separately.

### Extend the library

Share this file between the spec exporter and browser. Use the same library
for `library.toSpec()` and `createOpenUI({ css, library })`.

```js
import { createElement } from 'react';
import { z } from 'zod';
import { defineComponent } from '@openuidev/react-lang';
import { openuiLibrary } from '@openuidev/react-ui/genui-lib';

const StatusBadge = defineComponent({
  name: 'StatusBadge',
  description: 'Display a record status inside a Stack.',
  props: z.object({ status: z.enum(['New', 'Ready', 'Closed']) }),
  component: ({ props }) => createElement('strong', null, props.status),
});
export const library = openuiLibrary.extend({ components: { add: [StatusBadge] } });
```

For example, `root = Stack([StatusBadge("Ready")])` uses the new component.
For a restricted parent, add the component with
`{ component: StatusBadge, slots: ['Card.children'] }` in the add array.
The SDK also supports `components.override` and `components.remove`.

### Actions and data

By default, @ToAssistant asks the user to review the message, context and
submitted form values before sending them as ordinary chat text. They become
part of the conversation history. Never collect passwords or secrets. The
adapter supplies no tool provider and ignores URL and custom actions.
The model can use the server's existing chat tools under the usual policies.
A submission cannot approve a proposal.

For a custom review UI, supply `onAction(event, send)`. This **replaces**
the default handler. Validate the event type and payload, show the user
what will be sent, then call `send(text)`. Treat all model-controlled data
as untrusted, including links and image sources. Restrict remote images
with your app's CSP. Use `onError(errors)` for OpenUI diagnostics.

For the optional DOM integration test in this checkout, run these commands from
`frontend/client`. The core test suite still runs without dependencies.

```sh
npm install --no-save @openuidev/react-ui@0.20.6 @openuidev/react-lang@1.3.1 react@19 react-dom@19 zod@4 jsdom@26
npm run test:openui
```
