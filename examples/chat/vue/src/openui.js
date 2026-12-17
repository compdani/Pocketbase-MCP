import '@openuidev/react-ui/index.css'; // Popovers portalled into the document.
import css from '@openuidev/react-ui/index.css?inline';
import { createOpenUI } from '../../../../frontend/client/openui.mjs';
import { library } from './library.js';

export const openUI = createOpenUI({ library, css });
