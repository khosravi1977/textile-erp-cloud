import React from 'react';
import JoJoPilot from './JoJoPilot.jsx';

export default function JoJoHost({ api, tab, context, visibleTabs, onSelectTab }) {
  const canNavigate = (target) => visibleTabs.some(([id]) => id === target);
  return (
    <JoJoPilot
      api={api}
      tab={tab}
      context={context}
      canNavigate={canNavigate}
      onNavigate={(target) => { if (canNavigate(target)) onSelectTab(target); }}
    />
  );
}
