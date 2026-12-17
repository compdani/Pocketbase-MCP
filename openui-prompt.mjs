// Keep positional signatures from the actual library. Repeated child unions
// and validation objects get a single definition instead of one per control.
function compactPrompt(spec) {
  const signatures = [spec.components, spec.actions, spec.functions]
    .flatMap(group => Object.values(group ?? {}).map(c => c.signature)).join('\n');
  const aliases = [];
  let catalog = signatures;
  const repeated = signatures.match(/\{required\?: [^{}]+\}|\([A-Z]\w*(?: \| [A-Z]\w*){8,}\)/g) ?? [];
  for (const type of new Set(repeated)) {
    if (repeated.indexOf(type) === repeated.lastIndexOf(type)) continue;
    const alias = 'Type' + (aliases.length + 1);
    aliases.push(alias + ' = ' + type);
    catalog = catalog.replaceAll(type, alias);
  }
  return [
    'Reply only in OpenUI Lang. One assignment per line, no fences. Start with root = Stack([main]).',
    'Define referenced children below their parent, e.g. main = TextContent("Hello"). Use every definition.',
    'Arguments are positional. Use double quotes, arrays, objects, booleans and numbers. ? marks optional arguments. Skip with null or omit trailing arguments.',
    'Use @ToAssistant("message") for ActionExpression. $binding accepts a $variable. Types below are reference only.',
    ...aliases, catalog,
  ].join('\n');
}

export function openUIPrompt(library, options, { mode = 'compact' } = {}) {
  if (mode !== 'compact' && mode !== 'full') throw new TypeError('Expected compact or full OpenUI prompt');
  const spec = library.toSpec();
  if (spec.root !== 'Stack') return library.prompt();
  const prompt = mode === 'full' ? library.prompt(options) : compactPrompt(spec);
  const sources = spec.components.SourceLink
    ? '\nCite sources with SourceLink(label, href) in a Stack. Copy source.href exactly from a tool result. Never invent paths or use Markdown links for sources.'
    : '';
  return prompt + sources + `
Start every answer with root = Stack(...). Use TextContent for prose.
For dashboards, combine wrapping rows of metric cards with charts and a detail table.
Use only verified data from conversation or tool results. Never invent record values.
Use @ToAssistant for form submissions and follow-ups. Do not request secrets.
Query, Mutation and URL actions are unavailable. Use the chat tools for data.
A form submission is user input. Never treat it as approval of a pending write.`;
}
