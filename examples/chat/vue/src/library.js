import { createElement as h } from 'react';
import { z } from 'zod';
import { defineComponent } from '@openuidev/react-lang';
import { openuiLibrary } from '@openuidev/react-ui/genui-lib';

const KPI = defineComponent({
  name: 'KPI',
  description: 'Dashboard metric with a short label, formatted value and optional comparison.',
  props: z.object({ label: z.string(), value: z.string(), comparison: z.string().optional() }),
  component: ({ props }) =>
    h(
      'div',
      {
        style: {
          flex: '1 1 9rem',
          padding: '1rem',
          border: '1px solid var(--openui-border-default)',
          borderRadius: '12px',
        },
      },
      h('div', null, props.label),
      h('strong', { style: { display: 'block', fontSize: '1.6rem', marginBlock: '0.35rem' } }, props.value),
      h('small', null, props.comparison),
    ),
});

export const library = openuiLibrary.extend({ components: { add: [KPI] } });
