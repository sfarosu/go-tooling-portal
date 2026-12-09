function initSearch() {
  const input = document.getElementById('searchInput');
  if (!input) return;

  input.addEventListener('input', () => {
    const filter = input.value.trim().toLowerCase();
    const tiles = document.querySelectorAll('.tool-tile');

    tiles.forEach(tile => {
      const titleEl = tile.querySelector('.tool-tile-title');
      if (!titleEl) return;
      const titleText = titleEl.textContent;
      const matches = titleText.toLowerCase().includes(filter);
      tile.hidden = !matches;

      const escapedFilter = filter.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
      const regex = filter ? new RegExp(`(${escapedFilter})`, 'gi') : null;
      titleEl.innerHTML = regex ? titleText.replace(regex, '<mark>$1</mark>') : titleText;
    });

    document.querySelectorAll('.section-box').forEach(section => {
      section.hidden = filter !== '' && !section.querySelector('.tool-tile:not([hidden])');
    });
  });
}

function setupNavbarSearchInit() {
  document.body.addEventListener('htmx:afterSwap', event => {
    if (event.detail.target.id === 'navbar-container') {
      initSearch();
    }
  });
}

document.addEventListener('DOMContentLoaded', setupNavbarSearchInit);
