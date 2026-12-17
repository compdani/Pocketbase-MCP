import { readFileSync } from 'node:fs';
import { generateSystemPrompt } from '@openuidev/react-lang';
import { openuiPromptOptions } from '@openuidev/react-ui/genui-lib';
import { openUIPrompt } from '../../../frontend/client/openui-prompt.mjs';
import { library } from './src/library.js';

// Pass an exported Swift spec to target the native library, including host extensions.
const file = process.argv[2];
if (file) {
  const spec = JSON.parse(readFileSync(file, 'utf8'));
  const prompt = () => generateSystemPrompt({ library: spec, ...openuiPromptOptions });
  console.log(spec.root === 'Stack' ? openUIPrompt({ prompt }) : generateSystemPrompt({ library: spec }));
} else {
  console.log(openUIPrompt(library, openuiPromptOptions));
}
