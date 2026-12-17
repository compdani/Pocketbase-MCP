// Optional entry point. Keep React and the component library out of the core client.
import { Component, createElement as h, useState } from 'react';
import { createRoot } from 'react-dom/client';
import { z } from 'zod';
import { sourceLinkPath } from './source-link.mjs';
import { BuiltinActionType, Renderer, defineComponent, useIsStreaming } from '@openuidev/react-lang';
import { openuiLibrary, openuiPromptOptions } from '@openuidev/react-ui/genui-lib';
import { openUIPrompt as generatePrompt } from './openui-prompt.mjs';

export { sourceLinkPath };

// Keep the route policy and router local to this library, including when
// independent panels share a page. No DOM access during spec generation.
export function withSourceLinks({ library = openuiLibrary, basePath = '/admin', navigate } = {}) {
  if (!sourceLinkPath(basePath, basePath)) throw new TypeError('Invalid SourceLink basePath');
  const SourceLink = defineComponent({
    name: 'SourceLink',
    description: 'In-app source citation. Copy source.href exactly from a tool result.',
    props: z.object({ label: z.string(), href: z.string() }),
    component: ({ props }) => {
      const streaming = useIsStreaming();
      const path = sourceLinkPath(props.href, basePath);
      if (!path || streaming) return h('span', null, props.label);
      return h('a', {
        // A host document may have a cross-origin <base> or target="_blank".
        href: window.location.origin + path,
        target: '_self',
        onClick(event) {
          if (!navigate || event.defaultPrevented || event.button !== 0 ||
              event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
          event.preventDefault();
          navigate(path);
        },
      }, props.label);
    },
  });
  return library.extend({ components: { add: [SourceLink] } });
}

export function openUIPrompt(library = openuiLibrary, options) {
  return generatePrompt(library, openuiPromptOptions, options);
}

function program(entry) {
  if (entry.type !== 'text' || entry.role !== 'assistant') return null;
  const source = entry.content.trim().replace(/^```openui(?:-lang)?\s*\n/i, '').replace(/\n```$/, '');
  return /^root\s*=\s*[A-Z]\w*\s*\(/.test(source) ? source : null;
}

class Boundary extends Component {
  state = { failed: false };
  static getDerivedStateFromError() { return { failed: true }; }
  render() { return this.state.failed ? this.props.fallback : this.props.children; }
}

function Response({ response, ...options }) {
  const [invalid, setInvalid] = useState(false);
  const fallback = h('pre', { style: { whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' } }, response);
  return h(Boundary, { fallback, key: String(options.isStreaming) },
    h(Renderer, {
      ...options, response, publishObservability: false,
      onParseResult: result => setInvalid(
        (!result?.root && !result?.rootExpression) || result.meta.incomplete ||
        result.meta.unresolved.length > 0 || result.meta.errors.length > 0
      ),
    }),
    invalid && !options.isStreaming && h('details', null,
      h('summary', null, 'Some content could not be displayed. View source'), fallback));
}

// agent-panel uses a shadow tree. Share one sheet across rows and keep a React
// root per message so streaming updates and sidebar repaints preserve state.
export function createOpenUI({ css, library = openuiLibrary, onAction, onError } = {}) {
  return (panel, send) => {
    if (!panel.defineEntry) throw new TypeError('OpenUI requires defineEntry()');
    const sheet = new CSSStyleSheet();
    sheet.replaceSync((css || '').replaceAll(':root', ':host'));
    const rows = new Map();
    let busy = false;
    panel.defineEntry('openui', entry => {
      let row = rows.get(entry.id);
      if (!row) {
        const node = document.createElement('div');
        node.style.cssText = 'min-width:0;width:100%;overflow-wrap:anywhere';
        const shadow = node.attachShadow({ mode: 'open' });
        shadow.adoptedStyleSheets = [sheet];
        const mount = document.createElement('div');
        shadow.append(mount);
        row = { node, root: createRoot(mount) };
        rows.set(entry.id, row);
      }
      row.root.render(h(Response, {
        library, response: entry.content, isStreaming: entry.streaming, onError,
        onAction(event) {
          if (busy || entry.streaming || rows.get(entry.id) !== row) return;
          if (onAction) return onAction(event, text => {
            if (!busy && rows.get(entry.id) === row) send(text);
          });
          if (event.type !== BuiltinActionType.ContinueConversation) return;
          const { humanFriendlyMessage, formName, formState, params } = event;
          const data = formName && Object.hasOwn(formState || {}, formName) ? formState[formName] : undefined;
          let values = { ...params };
          if (data) {
            const fields = Object.entries(data).map(([key, field]) => [key, field?.value ?? field]);
            values = { ...values, [formName]: Object.fromEntries(fields) };
          }
          const message = [humanFriendlyMessage, Object.keys(values).length && JSON.stringify(values, null, 2)].filter(Boolean).join('\n');
          if (message && window.confirm('Send this message to chat?\n\n' + message)) send(message);
        },
      }));
      return row.node;
    });

    function prune(keep) {
      for (const [id, row] of rows) {
        if (keep.has(id)) continue;
        rows.delete(id);
        row.root.unmount();
      }
    }

    return {
      entries(entries, state) {
        busy = state.running || state.sending;
        const keep = new Set();
        const output = entries.map(entry => {
          const content = program(entry);
          if (!content) return entry;
          const id = JSON.stringify(['openui', state.activeConversationId, entry.id]);
          keep.add(id);
          const streaming = !!state.running && entry.id === 'turn:' + state.turn?.turnId;
          return { id, type: 'openui', content, streaming };
        });
        prune(keep);
        return output;
      },
      dispose() {
        panel.defineEntry('openui', null);
        prune(new Set());
      },
    };
  };
}
