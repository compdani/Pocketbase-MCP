import type { ActionEvent, Library, RendererProps } from '@openuidev/react-lang';
import type { AgentPanelBindingOptions } from './agent-panel.mjs';

export function sourceLinkPath(href: unknown, basePath?: string): string;
export function withSourceLinks(options?: {
  library?: Library;
  basePath?: string;
  navigate?: (path: string) => void;
}): Required<Library>;
export function openUIPrompt(library?: Library, options?: { mode?: 'compact' | 'full' }): string;
export function createOpenUI(options: {
  css: string;
  library?: Library;
  onAction?: (event: ActionEvent, send: (message: string) => void) => void;
  onError?: RendererProps['onError'];
}): NonNullable<AgentPanelBindingOptions['openUI']>;
