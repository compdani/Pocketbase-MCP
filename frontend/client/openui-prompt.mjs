export function openUIPrompt(library, options) {
  return library.prompt(options) + `
Start every answer with root = Stack(...). Use TextContent for prose.
For dashboards, combine wrapping rows of KPI cards with charts and a detail table.
Use only verified data from conversation or tool results. Never invent record values.
Use @ToAssistant for form submissions and follow-ups. Do not request secrets.
Query, Mutation and URL actions are unavailable. Use the chat tools for data.
A form submission is user input. Never treat it as approval of a pending write.`;
}
