import type { ActionEvent, Library, RendererProps } from '@openuidev/react-lang';
import type { AgentPanelBindingOptions } from './agent-panel.mjs';

export function openUIPrompt(library?: Library): string;
export function createOpenUI(options: {
  css: string;
  library?: Library;
  onAction?: (event: ActionEvent, send: (message: string) => void) => void;
  onError?: RendererProps['onError'];
}): NonNullable<AgentPanelBindingOptions['openUI']>;
