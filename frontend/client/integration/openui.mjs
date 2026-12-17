import { JSDOM } from 'jsdom';
import { strict as assert } from 'node:assert';
const { window } = new JSDOM('<!DOCTYPE html><html><body></body></html>', { pretendToBeVisual: true });
for (const name of [
  'window',
  'document',
  'HTMLElement',
  'Node',
  'Element',
  'MutationObserver',
  'HTMLInputElement',
  'SVGElement',
  'getComputedStyle',
  'requestAnimationFrame',
  'cancelAnimationFrame',
  'CSSStyleSheet',
])
  globalThis[name] = window[name];
globalThis.ResizeObserver = class {
  observe() {}
  disconnect() {}
  unobserve() {}
};
window.HTMLCanvasElement.prototype.getContext = () => ({
  measureText: (text) => ({ width: text.length * 8 }),
});
CSSStyleSheet.prototype.replaceSync = () => {};
const { createOpenUI, openUIPrompt } = await import('../openui.mjs');
const { act, createElement } = await import('react');
const { defineComponent } = await import('@openuidev/react-lang');
const { openuiLibrary } = await import('@openuidev/react-ui/genui-lib');
const { z } = await import('zod');
const KPI = defineComponent({
  name: 'KPI',
  description: 'A metric',
  props: z.object({ value: z.string() }),
  component: ({ props }) => createElement('strong', null, props.value),
});
const library = openuiLibrary.extend({ components: { add: [KPI] } });
const compact = openUIPrompt(library);
const full = openUIPrompt(library, { mode: 'full' });
assert.match(compact, /KPI\(value: string\)/);
assert.ok(compact.length < full.length / 2);
for (const name of Object.keys(library.toSpec().components)) {
  assert.ok(compact.includes('\n' + name + '('), name);
}
assert.match(full, /## Examples/);
assert.throws(() => openUIPrompt(library, { mode: 'unknown' }), TypeError);
const { bindAgentPanel } = await import('../agent-panel.mjs');
let render, sent;

const entry = {
  id: 'turn:t',
  type: 'text',
  role: 'assistant',
  content:
    'root = Stack([KPI("Sales"), Card([TextContent("May")]), chart, form])\nchart = BarChart(["May"], [Series("Sales", [20])])\nform = Form("trip", Buttons([Button("Plan", @ToAssistant("Plan trip"))]), [FormControl("City", Input("city", "Destination"))])',
};
const state = { turn: { turnId: 't' }, activeConversationId: 'c', running: true };
state.turn.text = entry.content;
state.messages = [
  { id: 'u', role: 'user', parts: [{ type: 'text', text: entry.content }] },
  { id: 'a', role: 'assistant', parts: [{ type: 'text', text: 'Plain text' }] },
];
const panel = new EventTarget();
panel.defineEntry = (type, fn) => {
  if (type === 'openui') render = fn;
};
const controller = Object.assign(new EventTarget(), {
  state,
  async send(text) {
    sent = text;
  },
});
const binding = bindAgentPanel(panel, controller, { openUI: createOpenUI({ library, css: '' }) });
assert.deepEqual(
  panel.entries.map((e) => e.type),
  ['text', 'text', 'openui'],
);
let node;
globalThis.IS_REACT_ACT_ENVIRONMENT = true;
await act(() => {
  node = render(panel.entries.at(-1));
  document.body.append(node);
});
const shadow = node.shadowRoot;
assert.equal(shadow.querySelector('button').disabled, true);
state.running = false;
binding.refresh();
await act(() => {
  assert.equal(render(panel.entries.at(-1)), node);
});
assert.match(shadow.textContent, /Sales/);
assert.match(shadow.textContent, /May/);
const input = shadow.querySelector('input');
window.confirm = () => false;
await act(() => shadow.querySelector('button').click());
assert.equal(sent, undefined);
window.confirm = () => true;
await act(() => {
  Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, 'Porto');
  input.dispatchEvent(new window.Event('input', { bubbles: true }));
});
await act(() => shadow.querySelector('button').click());
assert.match(sent, /Porto/);
assert.match(sent, /Plan trip/);
state.turn = null;
state.messages = [
  { id: 'saved', role: 'assistant', parts: [{ type: 'text', text: 'root = Stack([KPI("Restored")])' }] },
  { id: 'bad', role: 'assistant', parts: [{ type: 'text', text: 'root = Stack([MissingWidget("oops")])' }] },
];
let saved, bad;
await act(() => {
  binding.refresh();
  saved = render(panel.entries[0]);
  bad = render(panel.entries[1]);
});
assert.match(saved.shadowRoot.textContent, /Restored/);
assert.match(bad.shadowRoot.textContent, /MissingWidget/);
state.activeConversationId = 'other';
state.messages = [];
await act(() => binding.refresh());
binding.unbind();
assert.equal(render, null);
assert.equal(shadow.textContent, '');
assert.equal(saved.shadowRoot.textContent, '');
window.close();
