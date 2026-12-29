import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';

function HeadlessRoot() {
  return null;
}

const container = document.getElementById('root');
if (container) {
  createRoot(container).render(
    <StrictMode>
      <HeadlessRoot />
    </StrictMode>,
  );
}
