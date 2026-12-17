import { readFileSync } from 'node:fs';
import { generateSystemPrompt } from '@openuidev/react-lang';
import { openuiPromptOptions } from '@openuidev/react-ui/genui-lib';
import { openUIPrompt } from '../../../frontend/client/openui-prompt.mjs';
import { library } from './src/library.js';

// --spec exports the browser library for the Go runner's progressive discovery.
// A positional file supplies another library, including a Swift spec.
const args = process.argv.slice(2);
const flag = args[0]?.startsWith('--') ? args.shift() : undefined;
if ((flag && !['--spec', '--full'].includes(flag)) || args.length > 1) {
  throw new Error('Usage: node prompt.mjs [--spec | --full] [library.json]');
}
const spec = args.length ? JSON.parse(readFileSync(args[0], 'utf8')) : library.toSpec();
if (flag === '--spec') {
  console.log(JSON.stringify(spec));
} else {
  const target = args.length ? {
    toSpec: () => spec,
    prompt: options => generateSystemPrompt({ library: spec, ...options }),
  } : library;
  console.log(openUIPrompt(target, openuiPromptOptions, { mode: flag ? 'full' : 'compact' }));
}
